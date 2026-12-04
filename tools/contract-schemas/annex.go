package main

// Lectura del anexo A de docs/referencia/MODELO_DATOS_PARA_NUBE.md: el esquema de AD-EL POS
// tal como lo escribe pg_dump. De ahí salen las columnas, sus tipos y cuáles son obligatorias.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// annexColumn es una columna de una tabla del anexo.
type annexColumn struct {
	// Name es el nombre de la columna, sin comillas.
	Name string
	// Type es el tipo tal como lo escribe PostgreSQL: «numeric(18,2)», «timestamp with time zone».
	Type string
	// NotNull dice si la columna tiene NOT NULL.
	NotNull bool
}

// annexTable es una tabla del anexo.
type annexTable struct {
	// Name es el nombre de la tabla, sin el esquema «app.».
	Name string
	// PrimaryKey son las columnas de su llave primaria, en orden.
	PrimaryKey []string
	// Columns son sus columnas, en el orden del anexo.
	Columns []annexColumn
}

// column busca una columna por su nombre.
func (table *annexTable) column(name string) *annexColumn {
	for position := range table.Columns {
		if table.Columns[position].Name == name {
			return &table.Columns[position]
		}
	}
	return nil
}

// knownTypes son los tipos de PostgreSQL que el contrato sabe convertir a JSON, del más largo
// al más corto para que «text[]» se reconozca antes que «text».
var knownTypes = []string{
	"timestamp with time zone",
	"time without time zone",
	"text[]",
	"uuid",
	"text",
	"integer",
	"bigint",
	"smallint",
	"boolean",
	"date",
	"jsonb",
}

// numericPattern reconoce «numeric(p,s)» al principio de la definición de una columna.
var numericPattern = regexp.MustCompile(`^numeric\((\d+),(\d+)\)`)

// primaryKeyPattern reconoce la llave primaria, que pg_dump escribe aparte de la tabla.
var primaryKeyPattern = regexp.MustCompile(
	`ALTER TABLE ONLY app\.(\w+)\s+ADD CONSTRAINT \w+ PRIMARY KEY \(([^)]*)\);`)

// parseAnnex lee todas las tablas «app.*» del documento del modelo.
//
// Formato esperado (pg_dump): una línea «CREATE TABLE app.<tabla> (», una línea por columna o
// por restricción, y una línea «);». Una definición puede ocupar varias líneas si trae
// paréntesis (un CHECK con CASE, una columna generada): por eso se lleva la cuenta de los
// paréntesis abiertos.
func parseAnnex(document string) (map[string]*annexTable, error) {
	tables := map[string]*annexTable{}
	lines := strings.Split(document, "\n")
	for position := 0; position < len(lines); position++ {
		line := strings.TrimRight(lines[position], "\r")
		if !strings.HasPrefix(line, "CREATE TABLE app.") || !strings.HasSuffix(line, " (") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(line, "CREATE TABLE app."), " (")
		table := &annexTable{Name: name}

		// Se juntan las líneas de cada definición hasta que los paréntesis quedan cerrados.
		var definition strings.Builder
		depth := 0
		closed := false
		for position++; position < len(lines); position++ {
			inner := strings.TrimSpace(strings.TrimRight(lines[position], "\r"))
			if depth == 0 && inner == ");" {
				closed = true
				break
			}
			if definition.Len() > 0 {
				definition.WriteByte(' ')
			}
			definition.WriteString(inner)
			depth += strings.Count(inner, "(") - strings.Count(inner, ")")
			if depth > 0 {
				continue
			}
			text := strings.TrimSuffix(definition.String(), ",")
			definition.Reset()
			if text == "" || strings.HasPrefix(text, "CONSTRAINT ") {
				continue
			}
			column, err := parseColumn(text)
			if err != nil {
				return nil, fmt.Errorf("tabla %s: %w", name, err)
			}
			table.Columns = append(table.Columns, column)
		}
		if !closed {
			return nil, fmt.Errorf("tabla %s: no se encontró el cierre «);»", name)
		}
		tables[name] = table
	}

	for _, match := range primaryKeyPattern.FindAllStringSubmatch(document, -1) {
		table := tables[match[1]]
		if table == nil {
			continue
		}
		for _, part := range strings.Split(match[2], ",") {
			table.PrimaryKey = append(table.PrimaryKey, strings.Trim(strings.TrimSpace(part), `"`))
		}
	}
	return tables, nil
}

// parseColumn lee la definición de una columna: «nombre tipo [DEFAULT …] [NOT NULL]».
func parseColumn(text string) (annexColumn, error) {
	name, rest, found := strings.Cut(text, " ")
	if !found {
		return annexColumn{}, fmt.Errorf("columna sin tipo: %q", text)
	}
	column := annexColumn{Name: strings.Trim(name, `"`)}

	if match := numericPattern.FindString(rest); match != "" {
		column.Type = match
	} else {
		for _, known := range knownTypes {
			if rest == known || strings.HasPrefix(rest, known+" ") {
				column.Type = known
				break
			}
		}
	}
	if column.Type == "" {
		return annexColumn{}, fmt.Errorf("columna %s: tipo que el contrato no sabe convertir: %q", column.Name, rest)
	}

	// NOT NULL se busca fuera de los paréntesis: dentro puede haber un «IS NOT NULL» de una
	// expresión, que no es la restricción de la columna.
	column.NotNull = strings.Contains(outsideParentheses(rest[len(column.Type):]), "NOT NULL")
	return column, nil
}

// outsideParentheses devuelve el texto que queda fuera de cualquier paréntesis.
func outsideParentheses(text string) string {
	var result strings.Builder
	depth := 0
	for _, char := range text {
		switch char {
		case '(':
			depth++
		case ')':
			depth--
		default:
			if depth == 0 {
				result.WriteRune(char)
			}
		}
	}
	return result.String()
}

// numericParts devuelve la precisión y la escala de un tipo «numeric(p,s)».
func numericParts(postgresType string) (precision int, scale int, ok bool) {
	match := numericPattern.FindStringSubmatch(postgresType)
	if match == nil {
		return 0, 0, false
	}
	precision, _ = strconv.Atoi(match[1])
	scale, _ = strconv.Atoi(match[2])
	return precision, scale, true
}
