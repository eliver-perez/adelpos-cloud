package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
	"github.com/eliver-perez/adelpos-cloud/internal/challenges"
	"github.com/eliver-perez/adelpos-cloud/internal/cloudsig"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/ingest"
	"github.com/eliver-perez/adelpos-cloud/internal/linking"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// endpoint describe una ruta firmada.
type endpoint struct {
	// maxBody es el máximo del cuerpo tal como viaja.
	maxBody int64
	// allowGzip dice si la ruta admite Content-Encoding: gzip.
	allowGzip bool
	// requireJSON dice si el cuerpo es obligatorio y debe ser application/json.
	requireJSON bool
	// run es la lógica de la ruta. Corre dentro de la transacción de la cuenta, con la
	// vinculación ya bloqueada.
	run func(server *Server, ctx context.Context, tx pgx.Tx, call *signedCall) (any, *apierr.Error, error)
}

// Las cuatro rutas firmadas del contrato.
var (
	endpointStatus  = endpoint{maxBody: MaxSmallBody, run: runStatus}
	endpointLicense = endpoint{maxBody: MaxSmallBody, requireJSON: true, run: runLicense}
	endpointBatches = endpoint{maxBody: MaxBatchBody, allowGzip: true, requireJSON: true, run: runBatches}
	endpointUnlink  = endpoint{maxBody: MaxSmallBody, run: runUnlink}
)

// signedCall es una petición firmada ya verificada.
type signedCall struct {
	// link es la vinculación activa del par, bloqueada dentro de la transacción.
	link *state.Link
	// previousContact es la comunicación anterior a esta petición, o nil si es la primera.
	previousContact *time.Time
	// clock es la comparación de la hora del punto de venta con la de la nube.
	clock wire.Clock
	// body es el cuerpo ya descomprimido, y traveled el cuerpo tal como viajó.
	body     []byte
	traveled []byte
	// encoding es «gzip» si el cuerpo viajó comprimido.
	encoding string
	now      time.Time
}

// signed arma el manejador de una ruta firmada. Aplica, en orden, la verificación del
// contrato (sección «Peticiones firmadas»):
//
//  1. encabezados con formato válido;
//  2. el desafío es válido para «request» y para ese par, y se consume;
//  3. la firma es válida;
//  4. el par tiene una vinculación activa;
//  5. la cuenta y la sucursal están activas;
//  6. se anotan la última comunicación y la diferencia de hora;
//  7. límites del cuerpo y descompresión;
//  8. la lógica de la ruta.
//
// El tamaño del cuerpo tal como viaja se limita al leerlo, antes de verificar la firma: para
// verificarla hay que leerlo completo, y no se lee sin límite el cuerpo de una petición que
// todavía no se sabe de quién es.
func (server *Server) signed(route endpoint) handlerFunc {
	return func(writer *responseRecorder, request *http.Request, now time.Time) {
		ctx := request.Context()

		// 1. Encabezados.
		headers, rejection := cloudsig.ParseHeaders(request.Header)
		if rejection != nil {
			server.reject(writer, now, rejection)
			return
		}
		writer.serverID = headers.ServerID
		encoding, rejection := contentEncoding(request, route.allowGzip)
		if rejection != nil {
			server.reject(writer, now, rejection)
			return
		}
		if route.requireJSON {
			if rejection := checkJSONContentType(request); rejection != nil {
				server.reject(writer, now, rejection)
				return
			}
		}
		if request.ContentLength > route.maxBody {
			server.reject(writer, now, tooLarge(route.maxBody))
			return
		}

		// 2. El desafío. Se consume aquí, salga bien o mal lo que sigue.
		nonce, valid, err := challenges.Consume(ctx, server.options.Pool, headers.ChallengeID,
			cloudcontract.PurposeRequest, headers.ServerID, headers.PublicKey, now)
		if err != nil {
			server.fail(writer, request, now, err)
			return
		}
		if !valid {
			server.reject(writer, now, apierr.New(cloudcontract.CodeChallengeInvalid))
			return
		}

		// 3. La firma, sobre el cuerpo tal como viajó.
		traveled, rejection := readBody(writer, request, route.maxBody)
		if rejection != nil {
			server.reject(writer, now, rejection)
			return
		}
		if !headers.Verify(server.options.Environment, server.options.PublicHost, request.Method,
			request.RequestURI, encoding, nonce, traveled) {
			server.reject(writer, now, apierr.New(cloudcontract.CodeSignatureInvalid))
			return
		}

		// El límite de peticiones por instalación se aplica ya con la firma verificada: así
		// nadie más puede gastar las peticiones de una instalación.
		if allowed, wait := server.signedByPair.Allow(headers.RateKey()); !allowed {
			server.rateLimited(writer, now, wait)
			return
		}

		// 4. La vinculación del par.
		found, err := state.FindLink(ctx, server.options.Pool, headers.ServerID, headers.PublicKey)
		if err != nil {
			server.fail(writer, request, now, err)
			return
		}
		if rejection, err := server.refuseIfNotLinked(ctx, found, now); err != nil {
			server.fail(writer, request, now, err)
			return
		} else if rejection != nil {
			server.reject(writer, now, rejection)
			return
		}

		call := &signedCall{traveled: traveled, encoding: encoding, now: now}
		var response any
		closedMeanwhile := false
		err = db.InAccount(ctx, server.options.Pool, found.AccountID, func(tx pgx.Tx) error {
			link, err := state.LoadLink(ctx, tx, found.LinkID, found.BranchID)
			if err != nil {
				return err
			}
			if link == nil || !link.Active() {
				// La vinculación se cerró entre la consulta y el candado (por ejemplo, otra
				// computadora la acaba de reemplazar). Se responde fuera de la transacción.
				closedMeanwhile = true
				return nil
			}
			call.link = link

			// 5. La cuenta y la sucursal.
			if link.Suspended() {
				rejection = apierr.New(cloudcontract.CodeAccountSuspended)
				return nil
			}

			// 6. La última comunicación y la hora.
			call.previousContact = link.LastContactAt
			call.clock, err = state.NoteContact(ctx, tx, link, headers.POSTime, now, server.options.ClockWarningSeconds)
			if err != nil {
				return err
			}

			// 7. Descompresión, con límite.
			call.body = traveled
			if encoding == encodingGzip {
				call.body, rejection = gunzip(traveled, MaxDecompressedBatch)
				if rejection != nil {
					return nil
				}
			}

			// 8. La lógica de la ruta. Un rechazo del contrato no deshace la transacción: se
			//    conservan la última comunicación y las alertas que haya dejado.
			response, rejection, err = route.run(server, ctx, tx, call)
			return err
		})
		if err != nil {
			server.fail(writer, request, now, err)
			return
		}
		if closedMeanwhile {
			found, err := state.FindLink(ctx, server.options.Pool, headers.ServerID, headers.PublicKey)
			if err != nil {
				server.fail(writer, request, now, err)
				return
			}
			rejection, err = server.refuseIfNotLinked(ctx, found, now)
			if err != nil {
				server.fail(writer, request, now, err)
				return
			}
			if rejection == nil {
				// El par volvió a vincularse en ese instante: que reintente.
				rejection = apierr.New(cloudcontract.CodeUnavailable)
				rejection.RetryAfter = 1
			}
		}
		if rejection != nil {
			server.reject(writer, now, rejection)
			return
		}
		server.writeJSON(writer, http.StatusOK, response)
	}
}

// runStatus atiende GET /api/v1/status. Responde aunque «cloud» esté inactiva.
func runStatus(server *Server, ctx context.Context, tx pgx.Tx, call *signedCall) (any, *apierr.Error, error) {
	cloud, err := state.CloudOf(ctx, tx, server.trust, call.link, call.now)
	if err != nil {
		return nil, nil, err
	}
	data, err := state.DataOf(ctx, tx, call.link)
	if err != nil {
		return nil, nil, err
	}
	return wire.StatusResponse{
		Link:          state.LinkInfo(call.link),
		Cloud:         cloud,
		Data:          data,
		LastContactAt: state.FormatOptional(call.previousContact),
		Clock:         call.clock,
		ServerTime:    cloudcontract.FormatInstant(call.now),
	}, nil, nil
}

// runLicense atiende PUT /api/v1/license: la instalación entrega su licencia vigente. Se
// acepta aunque «cloud» esté inactiva: es justo la forma de volver a activarla.
func runLicense(server *Server, ctx context.Context, tx pgx.Tx, call *signedCall) (any, *apierr.Error, error) {
	fields, rejection := decodeObject(call.body)
	if rejection != nil {
		return nil, rejection, nil
	}
	licenseJWS, rejection := textField(fields, "license_jws")
	if rejection != nil {
		return nil, rejection, nil
	}
	if !looksLikeJWS(licenseJWS) {
		return nil, apierr.InvalidRequest("license_jws", "debe ser una licencia firmada (tres partes en base64url separadas por puntos)"), nil
	}

	result, rejection, err := linking.DeliverLicense(ctx, tx, server.trust, call.link, licenseJWS, call.now)
	if err != nil || rejection != nil {
		return nil, rejection, err
	}
	// El estado de «cloud» se evalúa después de guardar: ya refleja la licencia nueva.
	cloud, err := state.CloudOf(ctx, tx, server.trust, call.link, call.now)
	if err != nil {
		return nil, nil, err
	}
	return wire.LicenseResponse{
		License:    *result,
		Cloud:      cloud,
		Clock:      call.clock,
		ServerTime: cloudcontract.FormatInstant(call.now),
	}, nil, nil
}

// runBatches atiende POST /api/v1/batches: recibe un lote.
func runBatches(server *Server, ctx context.Context, tx pgx.Tx, call *signedCall) (any, *apierr.Error, error) {
	cloud, err := state.CloudOf(ctx, tx, server.trust, call.link, call.now)
	if err != nil {
		return nil, nil, err
	}

	// El lote original se guarda comprimido. Si viajó con gzip se guarda tal cual llegó.
	raw := call.traveled
	if call.encoding != encodingGzip {
		raw, err = compress(call.body)
		if err != nil {
			return nil, nil, err
		}
	}

	result, rejection, err := ingest.Handle(ctx, tx, ingest.Request{
		Link:  call.link,
		Cloud: cloud,
		Body:  call.body,
		Raw:   raw,
		Now:   call.now,
	})
	if err != nil || rejection != nil {
		return nil, rejection, err
	}
	data, err := state.DataOf(ctx, tx, call.link)
	if err != nil {
		return nil, nil, err
	}
	return wire.BatchResponse{
		Stream:           result.Stream,
		AcceptedSequence: result.Sequence,
		Duplicate:        result.Duplicate,
		Records:          result.Records,
		Checkpoints:      result.Checkpoints,
		Cloud:            cloud,
		Data:             data,
		Clock:            call.clock,
		ServerTime:       cloudcontract.FormatInstant(call.now),
	}, nil, nil
}

// runUnlink atiende POST /api/v1/unlink: la instalación se desvincula a sí misma. El cuerpo
// va vacío o con un objeto JSON, que se ignora.
func runUnlink(server *Server, ctx context.Context, tx pgx.Tx, call *signedCall) (any, *apierr.Error, error) {
	if len(call.body) > 0 {
		if _, rejection := decodeObject(call.body); rejection != nil {
			return nil, rejection, nil
		}
	}
	response, err := linking.Unlink(ctx, tx, call.link, call.now)
	if err != nil {
		return nil, nil, err
	}
	return response, nil, nil
}
