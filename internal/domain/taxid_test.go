package domain

import (
	"errors"
	"testing"
)

func TestNormalizeTaxID(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    TaxID
		wantErr bool
	}{
		{name: "NIF válido", raw: "12345678Z", want: TaxID{DocNIF, "12345678Z"}},
		{name: "NIF con guion y minúscula", raw: " 12345678-z ", want: TaxID{DocNIF, "12345678Z"}},
		{name: "NIF con puntos", raw: "12.345.678-Z", want: TaxID{DocNIF, "12345678Z"}},
		{name: "NIF ceros", raw: "00000000T", want: TaxID{DocNIF, "00000000T"}},
		{name: "NIF letra incorrecta", raw: "12345678A", wantErr: true},
		{name: "NIF K", raw: "K1234567L", want: TaxID{DocNIF, "K1234567L"}},
		{name: "NIE X", raw: "X1234567L", want: TaxID{DocNIE, "X1234567L"}},
		{name: "NIE Y", raw: "y1234567x", want: TaxID{DocNIE, "Y1234567X"}},
		{name: "NIE Z", raw: "Z1234567R", want: TaxID{DocNIE, "Z1234567R"}},
		{name: "NIE letra incorrecta", raw: "X1234567A", wantErr: true},
		{name: "CIF B dígito", raw: "B12345674", want: TaxID{DocCIF, "B12345674"}},
		{name: "CIF B exige dígito", raw: "B1234567D", wantErr: true},
		{name: "CIF G admite letra", raw: "G1234567D", want: TaxID{DocCIF, "G1234567D"}},
		{name: "CIF G admite dígito", raw: "G12345674", want: TaxID{DocCIF, "G12345674"}},
		{name: "CIF A exige dígito", raw: "A1234567D", wantErr: true},
		{name: "CIF A dígito", raw: "A12345674", want: TaxID{DocCIF, "A12345674"}},
		{name: "CIF P exige letra", raw: "P12345674", wantErr: true},
		{name: "CIF P letra", raw: "P1234567D", want: TaxID{DocCIF, "P1234567D"}},
		{name: "CIF control incorrecto", raw: "B12345675", wantErr: true},
		{name: "CIF control cero", raw: "B00000000", want: TaxID{DocCIF, "B00000000"}},
		{name: "CIF ejemplo oficial EIAC", raw: "B00000001", wantErr: true},
		{name: "longitud corta", raw: "1234567Z", wantErr: true},
		{name: "longitud larga", raw: "123456789Z", wantErr: true},
		{name: "vacío", raw: "", wantErr: true},
		{name: "prefijo desconocido", raw: "I1234567A", wantErr: true},
		{name: "caracteres no numéricos", raw: "1234A678Z", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeTaxID(tt.raw)
			if tt.wantErr {
				if !errors.Is(err, ErrDocumentoInvalido) {
					t.Fatalf("NormalizeTaxID(%q) error = %v, se esperaba ErrDocumentoInvalido", tt.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeTaxID(%q) error inesperado: %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("NormalizeTaxID(%q) = %+v, se esperaba %+v", tt.raw, got, tt.want)
			}
			if got.String() != tt.want.Numero {
				t.Errorf("String() = %q, se esperaba %q", got.String(), tt.want.Numero)
			}
		})
	}
}

func TestNormalizeOtherID(t *testing.T) {
	tests := []struct {
		name    string
		tipo    TipoDocumento
		raw     string
		want    string
		wantErr error
	}{
		{name: "pasaporte", tipo: DocPAS, raw: "ab-123456", want: "AB123456"},
		{name: "otro", tipo: DocOtros, raw: "P00000001A", want: "P00000001A"},
		{name: "vacío", tipo: DocPAS, raw: " - ", wantErr: ErrDocumentoInvalido},
		{name: "demasiado largo", tipo: DocOtros, raw: "123456789012345678901", wantErr: ErrDocumentoInvalido},
		{name: "no alfanumérico", tipo: DocPAS, raw: "AB#123", wantErr: ErrDocumentoInvalido},
		{name: "con tilde", tipo: DocPAS, raw: "ÑA123", wantErr: ErrDocumentoInvalido},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeOtherID(tt.tipo, tt.raw)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, se esperaba %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if got.Numero != tt.want || got.Tipo != tt.tipo {
				t.Errorf("= %+v, se esperaba {%s %s}", got, tt.tipo, tt.want)
			}
		})
	}

	if _, err := NormalizeOtherID(DocNIF, "12345678Z"); err == nil {
		t.Error("NormalizeOtherID con NIF: se esperaba error")
	}
}
