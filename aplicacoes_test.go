package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestFaixasDeAno(t *testing.T) {
	casos := []struct {
		aplicacao string
		esperado  [][2]int
	}{
		{"Carro | VW | Saveiro | 1997-1999", [][2]int{{1997, 1999}}},
		{"Carro | VW | Gol | 2008", [][2]int{{2008, 2008}}},
		{"Carro | VW | Gol | 2001-2003, 2005", [][2]int{{2001, 2003}, {2005, 2005}}},
		{"Carro | VW | Gol | 2012, 2016", [][2]int{{2012, 2012}, {2016, 2016}}},
		// Sem tipo: o último trecho continua sendo o dos anos.
		{"|Fiat | Palio 1.0 | 2008", [][2]int{{2008, 2008}}},
		// O número do modelo não é ano: só o último trecho conta.
		{"Carro | Peugeot | 2008 | 2015-2020", [][2]int{{2015, 2020}}},
		// Fora do formato: sem "|", sem anos.
		{"Peugeot 2008", nil},
		{"Carro | VW | Gol | ", nil},
	}
	for _, c := range casos {
		if got := faixasDeAno(c.aplicacao); !reflect.DeepEqual(got, c.esperado) {
			t.Errorf("faixasDeAno(%q) = %v, esperado %v", c.aplicacao, got, c.esperado)
		}
	}
}

func TestCoberturaDeAno(t *testing.T) {
	l := novaLinhaAplicacao("1", "Carro | VW | Gol | 2001-2003, 2005")
	for ano, cobre := range map[int]bool{2000: false, 2001: true, 2002: true, 2003: true, 2004: false, 2005: true, 2006: false} {
		if l.cobreAno(ano) != cobre {
			t.Errorf("2001-2003, 2005 cobre %d = %v, esperado %v", ano, !cobre, cobre)
		}
	}
	l = novaLinhaAplicacao("1", "Carro | VW | Gol | 2012, 2016")
	if l.cobreAno(2014) {
		t.Errorf("2012, 2016 não cobre 2014")
	}
	if !l.casa(grupoLivre("2016")) || l.casa(grupoLivre("2014")) {
		t.Errorf("ano digitado deveria casar pela faixa")
	}
}

func TestAnoDigitado(t *testing.T) {
	for p, ok := range map[string]bool{"2010": true, "1950": true, "1949": false, "9999": false, "201": false, "20100": false, "G2010": false} {
		if _, got := anoDigitado(p); got != ok {
			t.Errorf("anoDigitado(%q) = %v, esperado %v", p, got, ok)
		}
	}
}

func TestNormalizacaoCasaSemAcento(t *testing.T) {
	l := novaLinhaAplicacao("1", "Caminhão | Mercedes | Atego | 2010-2020")
	if !l.casa(dicionarioDeTeste().Interpretar("caminhao")[0]) {
		t.Errorf("caminhao deveria casar Caminhão (normal = %q)", l.Normal)
	}
	if l.Texto != "Caminhão | Mercedes | Atego | 2010-2020" {
		t.Errorf("texto original perdido: %q", l.Texto)
	}
	// O ano vale também como texto: "Peugeot 2008" é modelo, não faixa.
	if !novaLinhaAplicacao("1", "Carro | Peugeot | 2008 | 2015-2020").casa(grupoLivre("2008")) {
		t.Errorf("2008 deveria casar o modelo Peugeot 2008 como texto")
	}
}

func TestFormaCurtaSoPalavraInteira(t *testing.T) {
	g := Grupo{Original: "ESQUERDO", Formas: []string{"LE", "ESQUERDO"}}
	if novaLinhaAplicacao("1", "Carro | VW | Volante | 2010").casa(g) {
		t.Errorf("LE não pode casar VOLANTE")
	}
	if !novaLinhaAplicacao("1", "Carro | VW | Gol LD/LE | 2010").casa(g) {
		t.Errorf("LE deveria casar LD/LE")
	}
}

func TestMascaraPorLinha(t *testing.T) {
	grupos := []Grupo{grupoLivre("SAVEIRO"), grupoLivre("2010"), grupoLivre("FAROL")}
	l := novaLinhaAplicacao("1", "Carro | VW | Saveiro G5 | 2008-2013")
	if m := l.mascara(grupos); m != 0b011 {
		t.Errorf("máscara = %03b, esperado 011", m)
	}
}

// Produto de teste: o nome casa o grupo quando contém alguma forma.
func mascaraDoProduto(nome string, grupos []Grupo) uint32 {
	var m uint32
	for g, grupo := range grupos {
		for _, f := range grupo.Formas {
			if strings.Contains(nome, f) {
				m |= 1 << g
			}
		}
	}
	return m
}

func TestRegraDaMesmaLinha(t *testing.T) {
	d := dicionarioDeTeste()
	const produto = "FAROL GOL G4"

	casos := []struct {
		busca  string
		linhas []string
		entra  bool
	}{
		{"saveiro", []string{"Carro | VW | Gol (Saveiro/Parati) G4 | 1981-2026"}, true},
		{"farol saveiro", []string{"Carro | VW | Gol (Saveiro/Parati) G4 | 1981-2026"}, true},
		{"saveiro 2010", []string{"Carro | VW | Saveiro G3 | 1997-1999", "Carro | VW | Gol G5 | 2008-2013"}, false},
		{"saveiro 2010", []string{"Carro | VW | Saveiro G5 | 2008-2013"}, true},
		// Casa direto: não é entrada "só pela aplicação".
		{"farol gol", []string{"Carro | VW | Gol G4 | 2005-2014"}, false},
	}
	for _, c := range casos {
		var linhas []linhaAplicacao
		for _, a := range c.linhas {
			linhas = append(linhas, novaLinhaAplicacao("77", a))
		}
		ix := novoIndiceAplicacoes(linhas)
		grupos := d.Interpretar(c.busca)
		todos := todosOsBits(len(grupos))
		pm := mascaraDoProduto(produto, grupos)
		ms := ix.mascaras(grupos)
		entra := pm != todos && ix.entraPelaAplicacao(ms, "77", pm, todos)
		if entra != c.entra {
			t.Errorf("%q com %v: entra = %v, esperado %v", c.busca, c.linhas, entra, c.entra)
		}
		// O SQL decide com os pares: tem que dar a mesma resposta.
		codigos, mascaras := ix.pares(ms)
		pelosPares := false
		for i := range codigos {
			if codigos[i] == "77" && (pm|uint32(mascaras[i])) == todos {
				pelosPares = true
			}
		}
		if pm != todos && pelosPares != c.entra {
			t.Errorf("%q: pares %v/%v discordam da regra", c.busca, codigos, mascaras)
		}
	}
}

func TestParesDistintosSemZero(t *testing.T) {
	ix := novoIndiceAplicacoes([]linhaAplicacao{
		novaLinhaAplicacao("1", "Carro | VW | Saveiro | 2008"),
		novaLinhaAplicacao("1", "Carro | VW | Saveiro Cross | 2009"),
		novaLinhaAplicacao("1", "Carro | VW | Gol | 2008"),
		novaLinhaAplicacao("2", "Carro | VW | Saveiro | 2008"),
	})
	codigos, mascaras := ix.pares(ix.mascaras([]Grupo{grupoLivre("SAVEIRO")}))
	if !reflect.DeepEqual(codigos, []string{"1", "2"}) || !reflect.DeepEqual(mascaras, []int64{1, 1}) {
		t.Errorf("pares = %v %v", codigos, mascaras)
	}
}

func TestEscolherAplicacao(t *testing.T) {
	ix := novoIndiceAplicacoes([]linhaAplicacao{
		novaLinhaAplicacao("9", "Carro | VW | Saveiro G5 | 2008-2013"),
		novaLinhaAplicacao("9", "Carro | VW | Gol G5 | 2008-2013"),
		novaLinhaAplicacao("9", "Carro | VW | Saveiro Cross | 2010-2014"),
		novaLinhaAplicacao("9", "Carro | VW | Saveiro G3 | 1997-1999"),
	})
	grupos := []Grupo{grupoLivre("FAROL"), grupoLivre("SAVEIRO"), grupoLivre("2010")}
	ms := ix.mascaras(grupos)
	// O produto casa só "FAROL"; faltam SAVEIRO e 2010 na mesma linha.
	texto, outras, ok := ix.escolherAplicacao(ms, "9", 0b001, todosOsBits(3))
	if !ok || texto != "Carro | VW | Saveiro Cross | 2010-2014" || outras != 1 {
		t.Errorf("escolha = %q, outras %d, ok %v", texto, outras, ok)
	}
	if _, _, ok := ix.escolherAplicacao(ms, "inexistente", 0, todosOsBits(3)); ok {
		t.Errorf("código sem linhas não pode escolher aplicação")
	}
}

func TestCompletarAplicacao(t *testing.T) {
	ix := novoIndiceAplicacoes([]linhaAplicacao{novaLinhaAplicacao("5", "Carro | VW | Saveiro | 2008")})
	grupos := []Grupo{grupoLivre("SAVEIRO")}
	ms := ix.mascaras(grupos)

	direto := map[string]interface{}{"pro_codigo": "5", "so_aplicacao": false, "pm": int64(1)}
	completarAplicacao(direto, ix, ms, 1)
	if _, tem := direto["pm"]; tem || direto["so_aplicacao"] != false || direto["aplicacao_texto"] != nil {
		t.Errorf("casamento direto: %v", direto)
	}

	pela := map[string]interface{}{"pro_codigo": "5", "so_aplicacao": true, "pm": int64(0)}
	completarAplicacao(pela, ix, ms, 1)
	if pela["aplicacao_texto"] != "Carro | VW | Saveiro | 2008" || pela["aplicacao_outras"] != 0 {
		t.Errorf("pela aplicação: %v", pela)
	}

	// Sem a coluna (consulta sem ramo de aplicação) o campo sai false.
	sem := map[string]interface{}{"pro_codigo": "5"}
	completarAplicacao(sem, ix, nil, 1)
	if sem["so_aplicacao"] != false {
		t.Errorf("so_aplicacao deveria sair sempre: %v", sem)
	}
}

func TestTrocaDoIndice(t *testing.T) {
	antes := indiceAtual.Load()
	defer indiceAtual.Store(antes)

	indiceAtual.Store(nil)
	if len(indiceVigente().linhas) != 0 {
		t.Errorf("sem carga, o índice vigente deve ser vazio")
	}
	velho := novoIndiceAplicacoes([]linhaAplicacao{novaLinhaAplicacao("1", "Carro | VW | Gol | 2008")})
	indiceAtual.Store(velho)
	emUso := indiceVigente()
	novo := novoIndiceAplicacoes([]linhaAplicacao{
		novaLinhaAplicacao("1", "Carro | VW | Gol | 2008"),
		novaLinhaAplicacao("2", "Carro | VW | Fox | 2010"),
	})
	indiceAtual.Store(novo)
	if len(emUso.linhas) != 1 {
		t.Errorf("quem já pegou o índice continua com o antigo inteiro")
	}
	if indiceVigente() != novo || len(indiceVigente().porCodigo) != 2 {
		t.Errorf("a troca deveria valer para a próxima busca")
	}
}
