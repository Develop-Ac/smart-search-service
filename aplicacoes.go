package main

import (
	"database/sql"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

/*
   Índice em memória das aplicações de `products_aplicacao`.

   Cada linha da tabela é UM veículo: "Tipo | Montadora | Modelo | Anos"
   ("Ônibus | AGRALE | Volare A6 … | 2001-2026", às vezes com o tipo vazio).
   É ali que mora o veículo de peça que a descrição não cita: "PALHETA ONIBUS
   28' PARAFUSO" (2871) só aparece em "palheta onibus agrale" porque AGRALE
   está na aplicação.

   Normalizar as ~186 mil linhas a cada busca, no Postgres, custava ~3 s por
   chamada. Aqui elas são normalizadas uma vez na carga e a busca só compara
   texto em memória. A tabela é carregada por fora do portal, a qualquer
   momento, por isso o índice é recarregado a cada `intervaloRecargaAplicacoes`.
*/

const intervaloRecargaAplicacoes = 10 * time.Minute

// Até 30 palavras cabem na máscara de bits (int4 no Postgres, sem sinal).
const maxGruposAplicacao = 30

type linhaAplicacao struct {
	Codigo string   // products.pro_codigo
	Texto  string   // como está no cadastro, aparado — é o que o portal mostra
	Normal string   // caixa alta e sem acento, como a busca compara
	Faixas [][2]int // anos do último trecho; ano único = faixa de um ano
}

type indiceAplicacoes struct {
	linhas    []linhaAplicacao
	porCodigo map[string][]int // código → posições em `linhas`
}

// O índice em uso. Trocado inteiro a cada recarga: quem já pegou o ponteiro
// continua com o índice antigo, completo, até o fim da busca.
var indiceAtual atomic.Pointer[indiceAplicacoes]

func indiceVigente() *indiceAplicacoes {
	if ix := indiceAtual.Load(); ix != nil {
		return ix
	}
	return &indiceAplicacoes{}
}

var reAno = regexp.MustCompile(`(\d{4})(?:\s*-\s*(\d{4}))?`)

/*
   faixasDeAno lê os anos do ÚLTIMO trecho da aplicação: "1997-1999",
   "2008", "2001-2003, 2005". Só o último trecho: o modelo também tem número
   ("Peugeot 2008") e não é ano. Linha sem "|" não tem trecho de anos.
*/
func faixasDeAno(aplicacao string) [][2]int {
	i := strings.LastIndex(aplicacao, "|")
	if i < 0 {
		return nil
	}
	var faixas [][2]int
	for _, m := range reAno.FindAllStringSubmatch(aplicacao[i+1:], -1) {
		de, _ := strconv.Atoi(m[1])
		ate := de
		if m[2] != "" {
			ate, _ = strconv.Atoi(m[2])
		}
		if ate < de {
			de, ate = ate, de
		}
		faixas = append(faixas, [2]int{de, ate})
	}
	return faixas
}

func novaLinhaAplicacao(codigo, aplicacao string) linhaAplicacao {
	texto := strings.TrimSpace(aplicacao)
	return linhaAplicacao{
		Codigo: strings.TrimSpace(codigo),
		Texto:  texto,
		Normal: normalizarTermo(texto),
		Faixas: faixasDeAno(texto),
	}
}

func novoIndiceAplicacoes(linhas []linhaAplicacao) *indiceAplicacoes {
	ix := &indiceAplicacoes{linhas: linhas, porCodigo: map[string][]int{}}
	for i, l := range linhas {
		ix.porCodigo[l.Codigo] = append(ix.porCodigo[l.Codigo], i)
	}
	return ix
}

// anoDigitado devolve o ano quando a palavra É um ano plausível de veículo:
// quatro dígitos, de 1950 até o ano que vem (modelo do ano seguinte).
func anoDigitado(palavra string) (int, bool) {
	if len(palavra) != 4 || !apenasDigitos(palavra) {
		return 0, false
	}
	ano, _ := strconv.Atoi(palavra)
	return ano, ano >= 1950 && ano <= time.Now().Year()+1
}

func (l linhaAplicacao) cobreAno(ano int) bool {
	for _, f := range l.Faixas {
		if ano >= f[0] && ano <= f[1] {
			return true
		}
	}
	return false
}

func caractereDePalavra(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

/*
   contemPalavraInteira reproduz em Go o `\mFORMA\M` do Postgres usado para
   forma curta (ver `condicaoDeForma`): \m é início de palavra (antes não é
   letra/dígito, depois é) e \M é fim de palavra (antes é, depois não é).
   "LE" casa "LD/LE", não "VOLANTE".
*/
func contemPalavraInteira(texto, forma string) bool {
	rs, fs := []rune(texto), []rune(forma)
	if len(fs) == 0 || len(fs) > len(rs) {
		return false
	}
	ePalavra := func(i int) bool { return i >= 0 && i < len(rs) && caractereDePalavra(rs[i]) }
	for i := 0; i+len(fs) <= len(rs); i++ {
		if string(rs[i:i+len(fs)]) != forma {
			continue
		}
		fim := i + len(fs)
		if !ePalavra(i-1) && ePalavra(i) && ePalavra(fim-1) && !ePalavra(fim) {
			return true
		}
	}
	return false
}

/*
   casa diz se a linha atende a uma palavra da busca: o texto normalizado
   contém alguma forma do grupo (forma curta do dicionário só como palavra
   inteira, como no SQL) ou a palavra é um ano que alguma faixa da linha
   cobre. "2012, 2016" não cobre 2014; o ano também vale como texto, porque
   "2008" pode ser o modelo Peugeot.
*/
func (l linhaAplicacao) casa(g Grupo) bool {
	for _, forma := range g.Formas {
		if formaCurta(forma) && forma != g.Original {
			if contemPalavraInteira(l.Normal, forma) {
				return true
			}
		} else if strings.Contains(l.Normal, forma) {
			return true
		}
	}
	if ano, ok := anoDigitado(g.Original); ok && l.cobreAno(ano) {
		return true
	}
	return false
}

// mascara tem o bit g ligado quando a linha casa o grupo g.
func (l linhaAplicacao) mascara(grupos []Grupo) uint32 {
	var m uint32
	for g, grupo := range grupos {
		if l.casa(grupo) {
			m |= 1 << g
		}
	}
	return m
}

func todosOsBits(n int) uint32 {
	return uint32(1)<<n - 1
}

// mascaras calcula, para cada linha do índice, os grupos que ela casa.
func (ix *indiceAplicacoes) mascaras(grupos []Grupo) []uint32 {
	ms := make([]uint32, len(ix.linhas))
	for i, l := range ix.linhas {
		ms[i] = l.mascara(grupos)
	}
	return ms
}

/*
   pares devolve os (código, máscara) distintos com máscara ≠ 0 — é o que
   vai para o SQL. A regra "da mesma linha" fica toda aqui: uma linha leva a
   máscara dela, nunca a soma das linhas do código. "saveiro 2010" com
   "Saveiro | 1997-1999" e "Gol | 2008-2013" gera duas máscaras parciais, e
   nenhuma completa a busca.
*/
func (ix *indiceAplicacoes) pares(ms []uint32) (codigos []string, mascaras []int64) {
	vistos := map[string]map[uint32]bool{}
	for i, m := range ms {
		if m == 0 {
			continue
		}
		c := ix.linhas[i].Codigo
		if vistos[c] == nil {
			vistos[c] = map[uint32]bool{}
		}
		if !vistos[c][m] {
			vistos[c][m] = true
			codigos = append(codigos, c)
			mascaras = append(mascaras, int64(m))
		}
	}
	return codigos, mascaras
}

/*
   entraPelaAplicacao: o produto `pm` (grupos que ele casa sozinho) entra
   quando UMA linha do código completa o que falta. É a mesma conta do
   EXISTS no SQL — existe aqui para a regra ser testada sem banco.
*/
func (ix *indiceAplicacoes) entraPelaAplicacao(ms []uint32, codigo string, pm, todos uint32) bool {
	_, _, ok := ix.escolherAplicacao(ms, codigo, pm, todos)
	return ok
}

/*
   escolherAplicacao acha, entre as linhas do código, as que cobrem as
   palavras que o produto não casa. Devolve a primeira em ordem alfabética
   (a que o portal mostra) e quantas outras também serviriam.
*/
func (ix *indiceAplicacoes) escolherAplicacao(ms []uint32, codigo string, pm, todos uint32) (texto string, outras int, ok bool) {
	falta := todos &^ pm
	var servem []string
	for _, i := range ix.porCodigo[codigo] {
		if ms[i]&falta == falta {
			servem = append(servem, ix.linhas[i].Texto)
		}
	}
	if len(servem) == 0 {
		return "", 0, false
	}
	sort.Strings(servem)
	return servem[0], len(servem) - 1, true
}

func carregarAplicacoes(db *sql.DB) (*indiceAplicacoes, error) {
	rows, err := db.Query(`SELECT pro_codigo, aplicacao FROM public.products_aplicacao WHERE aplicacao IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var linhas []linhaAplicacao
	for rows.Next() {
		var codigo sql.NullString
		var aplicacao string
		if err := rows.Scan(&codigo, &aplicacao); err != nil {
			return nil, err
		}
		if !codigo.Valid {
			continue
		}
		linhas = append(linhas, novaLinhaAplicacao(codigo.String, aplicacao))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return novoIndiceAplicacoes(linhas), nil
}

// recarregarAplicacoes troca o índice; se a carga falhar, o anterior fica.
func recarregarAplicacoes(db *sql.DB) {
	detectarColunas(db)
	if !temAplicacao {
		log.Printf("[APLICACOES] products_aplicacao não existe — busca segue sem aplicações")
		return
	}
	inicio := time.Now()
	ix, err := carregarAplicacoes(db)
	if err != nil {
		log.Printf("[APLICACOES] carga falhou (%v) — mantido o índice anterior (%d linhas)",
			err, len(indiceVigente().linhas))
		return
	}
	indiceAtual.Store(ix)
	log.Printf("[APLICACOES] %d linhas de %d códigos carregadas em %v",
		len(ix.linhas), len(ix.porCodigo), time.Since(inicio).Round(time.Millisecond))
}

// IniciarAplicacoes carrega o índice ao subir e o recarrega periodicamente.
// Sem a carga inicial o serviço sobe assim mesmo: a busca segue por nome e
// código, e o próximo ciclo tenta de novo.
func IniciarAplicacoes(db *sql.DB) {
	recarregarAplicacoes(db)
	go func() {
		for range time.Tick(intervaloRecargaAplicacoes) {
			recarregarAplicacoes(db)
		}
	}()
}
