package httpapi

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"unicode/utf8"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/apierr"
)

// Límites de tamaño (contrato, sección «Límites»).
const (
	// MaxBatchBody es el máximo del cuerpo de un lote tal como viaja (comprimido o no).
	MaxBatchBody = 4 << 20
	// MaxSmallBody es el máximo del cuerpo de cualquier otra petición.
	MaxSmallBody = 64 << 10
	// MaxDecompressedBatch es el máximo de un lote ya descomprimido.
	MaxDecompressedBatch = 32 << 20
)

// encodingGzip es el único Content-Encoding admitido, y solo en los lotes.
const encodingGzip = "gzip"

// readBody lee el cuerpo de una petición con un límite de tamaño. Si el cuerpo es más grande
// devuelve «payload_too_large» sin haber leído más que el límite.
func readBody(writer http.ResponseWriter, request *http.Request, limit int64) ([]byte, *apierr.Error) {
	if request.ContentLength > limit {
		return nil, tooLarge(limit)
	}
	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, limit))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, tooLarge(limit)
		}
		return nil, apierr.InvalidRequest("(cuerpo)", "el cuerpo de la petición no se pudo leer completo")
	}
	return body, nil
}

// tooLarge arma el rechazo «payload_too_large» con el límite que se pasó.
func tooLarge(limit int64) *apierr.Error {
	return apierr.New(cloudcontract.CodePayloadTooLarge).With("limit_bytes", limit)
}

// gunzip descomprime un cuerpo gzip con un límite: lee como máximo limit bytes y, si el
// contenido es más grande, lo rechaza sin seguir descomprimiendo. Es la protección contra
// las «bombas de descompresión»: unos pocos kilobytes que se expanden a gigabytes.
func gunzip(compressed []byte, limit int64) ([]byte, *apierr.Error) {
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, apierr.InvalidRequest("(cuerpo)", "el cuerpo no es gzip válido")
	}
	defer reader.Close()
	plain, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, apierr.InvalidRequest("(cuerpo)", "el cuerpo no es gzip válido")
	}
	if int64(len(plain)) > limit {
		return nil, apierr.New(cloudcontract.CodePayloadTooLarge).
			With("limit_bytes", limit).
			With("decompressed", true)
	}
	return plain, nil
}

// compress comprime con gzip un cuerpo que llegó sin comprimir, para guardarlo como lote
// original. Usa el nivel más rápido: lo que importa es no frenar la recepción.
func compress(plain []byte) ([]byte, error) {
	var packed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&packed, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(plain); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

// checkJSONContentType exige Content-Type: application/json (con cualquier parámetro, como
// charset). Si es otro devuelve «unsupported_media_type».
func checkJSONContentType(request *http.Request) *apierr.Error {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return apierr.New(cloudcontract.CodeUnsupportedMediaType).
			With("expected", "application/json")
	}
	return nil
}

// contentEncoding lee el encabezado Content-Encoding. allowGzip dice si la ruta admite gzip
// (solo los lotes). Cualquier otro valor se rechaza con «unsupported_media_type».
func contentEncoding(request *http.Request, allowGzip bool) (string, *apierr.Error) {
	values := request.Header.Values("Content-Encoding")
	if len(values) == 0 {
		return "", nil
	}
	encoding := strings.Join(values, ",")
	if allowGzip && encoding == encodingGzip {
		return encodingGzip, nil
	}
	rejection := apierr.New(cloudcontract.CodeUnsupportedMediaType).With("content_encoding", encoding)
	if allowGzip {
		rejection.With("expected", encodingGzip)
	}
	return "", rejection
}

// decodeObject lee un cuerpo JSON que debe ser un objeto. Los campos desconocidos se
// conservan en el mapa y quien llama los ignora: así una versión futura del punto de venta
// puede mandar campos nuevos.
func decodeObject(body []byte) (map[string]json.RawMessage, *apierr.Error) {
	if !utf8.Valid(body) {
		return nil, apierr.InvalidRequest("(cuerpo)", "el cuerpo debe ser JSON en UTF-8")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, apierr.InvalidRequest("(cuerpo)", "el cuerpo debe ser un objeto JSON")
	}
	return fields, nil
}

// textField lee un campo de texto obligatorio de un objeto JSON.
func textField(fields map[string]json.RawMessage, name string) (string, *apierr.Error) {
	raw, present := fields[name]
	if !present {
		return "", apierr.InvalidRequest(name, "falta este campo")
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", apierr.InvalidRequest(name, "debe ser un texto")
	}
	return text, nil
}

// clientIP devuelve la dirección real de quien hace la petición.
//
// Si la conexión viene de un proxy de confianza (Nginx en la misma máquina), toma la última
// dirección de X-Forwarded-For que no sea de un proxy de confianza. Si viene de cualquier
// otro lado, usa la dirección de la conexión e ignora el encabezado: cualquiera puede
// escribir lo que quiera en X-Forwarded-For.
func clientIP(request *http.Request, trusted []netip.Prefix) string {
	remote := remoteAddress(request.RemoteAddr)
	if !remote.IsValid() {
		return request.RemoteAddr
	}
	if !isTrusted(remote, trusted) {
		return remote.String()
	}
	forwarded := strings.Split(strings.Join(request.Header.Values("X-Forwarded-For"), ","), ",")
	for index := len(forwarded) - 1; index >= 0; index-- {
		address, err := netip.ParseAddr(strings.TrimSpace(forwarded[index]))
		if err != nil {
			break
		}
		address = address.Unmap()
		if !isTrusted(address, trusted) {
			return address.String()
		}
	}
	return remote.String()
}

// ClientIP es la dirección del cliente de una petición, con las mismas reglas que la API:
// X-Forwarded-For solo se cree si la conexión viene de un proxy de confianza. La usa también
// el panel de administración.
func ClientIP(request *http.Request, trusted []netip.Prefix) string {
	return clientIP(request, trusted)
}

// remoteAddress lee la dirección de una conexión («127.0.0.1:53211»).
func remoteAddress(hostPort string) netip.Addr {
	host, _, err := net.SplitHostPort(hostPort)
	if err != nil {
		host = hostPort
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return address.Unmap()
}

// isTrusted dice si una dirección es de un proxy de confianza.
func isTrusted(address netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}
