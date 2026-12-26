package ui

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/IProxymate/GoZapret/internal/domain"
)

type connectionChoice struct {
	title, explanation, filter, port, payload, prefix string
}

var connections = []connectionChoice{
	{"Сайты через HTTPS", "Обычное защищённое соединение браузера. Выберите этот вариант, если не знаете, какой протокол использует сайт.", "filter-tcp", "443", "tls_client_hello", "tls_"},
	{"Сайты через HTTP/3 (QUIC)", "Некоторые браузеры и видеосервисы используют UDP. Это правило не затронет обычные HTTPS-соединения по TCP.", "filter-udp", "443", "quic_initial", "quic_"},
	{"Сайты через HTTP", "Для страниц, адрес которых начинается с http:// без буквы s. Защищённые HTTPS-страницы останутся без изменений.", "filter-tcp", "80", "http_req", ""},
	{"UDP по портам", "Для игр, звонков и других приложений. Укажите порты сервера из документации приложения. Правило обработает первый исходящий пакет каждого потока.", "filter-udp", "", "", ""},
}

func (p connectionChoice) genericUDP() bool { return p.filter == "filter-udp" && p.payload == "" }
func (p connectionChoice) acceptsSample(name string) bool {
	if p.genericUDP() {
		return name == "ACTIVE_GAME" || name == "ACTIVE_DISCORD" || strings.HasPrefix(name, "stun") || strings.HasPrefix(name, "udp_") || name == "fake_default_quic" || strings.HasPrefix(name, "quic_")
	}
	return p.prefix != "" && strings.HasPrefix(name, p.prefix)
}

type audienceChoice struct{ title, kind, example, help string }

var audiences = []audienceChoice{
	{"Указать сайты", "hostlist-domains", "example.org, video.example.org", "Введите домены без https:// и пути. Разделяйте названия запятыми или пробелами."},
	{"Выбрать файл с доменами", "hostlist", "", "Подходит, если список сайтов уже есть в папке lists. Выберите файл со списком доменов."},
	{"Указать IP-адреса или подсети", "ipset-ip", "192.0.2.1, 198.51.100.0/24", "Правило применяется к адресам серверов. Один адрес могут использовать несколько сайтов."},
	{"Выбрать файл с IP-адресами", "ipset", "", "Выберите из папки lists файл с адресами или подсетями. Правило охватит все сайты на этих адресах."},
	{"Все соединения выбранного типа", "", "", "Ограничения по адресам не будет. Правило затронет все подходящие соединения на этом компьютере."},
}

type wizardModel struct {
	connection, audience                          int
	ports, target, exclude, action, blob, repeats string
}

func (m *wizardModel) chooseConnection(i int) {
	m.connection = i
	m.ports = connections[i].port
	m.blob = ""
	m.repeats = "2"
	if connections[i].genericUDP() && strings.HasPrefix(audiences[m.audience].kind, "hostlist") {
		m.audience = slices.IndexFunc(audiences, func(a audienceChoice) bool { return a.kind == "ipset-ip" })
		m.target, m.exclude = "", ""
	}
	m.action = "multisplit"
	if connections[i].filter == "filter-udp" {
		m.action = "fake"
	}
}
func normalizeTargets(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' || r == '\t' || r == '\r' || r == ';' }), ",")
}

func (m wizardModel) rules(step int) ([]domain.Directive, error) {
	p, a := connections[m.connection], audiences[m.audience]
	filter := domain.Directive{Kind: p.filter, Value: strings.TrimSpace(m.ports)}
	if err := filter.Validate(); err != nil {
		return nil, fmt.Errorf("Укажите порт от 1 до 65535 или диапазон по возрастанию")
	}
	ds := []domain.Directive{filter}
	if step == 0 {
		return ds, nil
	}
	if p.genericUDP() && strings.HasPrefix(a.kind, "hostlist") {
		return nil, fmt.Errorf("Для UDP укажите IP-адреса или выберите все соединения")
	}
	if a.kind != "" {
		target := strings.TrimSpace(m.target)
		if a.example != "" {
			target = normalizeTargets(target)
		}
		d := domain.Directive{Kind: a.kind, Value: target}
		if d.Validate() != nil {
			return nil, fmt.Errorf("Проверьте адреса или выберите файл. %s", a.help)
		}
		ds = append(ds, d)
		if m.exclude != "" {
			k := map[string]string{"hostlist": "hostlist-exclude", "hostlist-domains": "hostlist-exclude-domains", "ipset": "ipset-exclude", "ipset-ip": "ipset-exclude-ip"}[a.kind]
			value := strings.TrimSpace(m.exclude)
			if a.example != "" {
				value = normalizeTargets(value)
			}
			ex := domain.Directive{Kind: k, Value: value}
			if ex.Validate() != nil {
				return nil, fmt.Errorf("Проверьте формат исключений")
			}
			if strings.EqualFold(value, target) {
				return nil, fmt.Errorf("Список исключений совпадает с основным списком")
			}
			ds = append(ds, ex)
		}
	}
	if step == 1 {
		return ds, nil
	}
	action := domain.Directive{Kind: "lua-desync", Value: m.action}
	switch m.action {
	case "fake":
		if !p.acceptsSample(m.blob) {
			return nil, fmt.Errorf("Выберите образец данных из комплекта")
		}
		n, err := strconv.Atoi(m.repeats)
		if err != nil || n < 1 || n > 100 || strconv.Itoa(n) != m.repeats {
			return nil, fmt.Errorf("Число повторов должно быть целым от 1 до 100")
		}
		action.Params = []domain.Parameter{{Key: "blob", Value: m.blob}, {Key: "repeats", Value: m.repeats}}
	case "multisplit":
		if p.filter != "filter-tcp" {
			return nil, fmt.Errorf("Разделение доступно только для TCP")
		}
		action.Params = []domain.Parameter{{Key: "pos", Value: "1"}}
	default:
		return nil, fmt.Errorf("Выберите способ обработки")
	}
	if p.genericUDP() {
		return append(ds, domain.Directive{Kind: "out-range", Value: "n1-n1"}, action), nil
	}
	return append(ds, domain.Directive{Kind: "payload", Value: p.payload}, action), nil
}

// Открываем простой редактор только при точном обратном преобразовании.
func readWizard(c domain.CustomStrategy) (wizardModel, bool) {
	var m wizardModel
	if c.Schema != 2 || len(c.Directives) < 3 {
		return m, false
	}
	ds := c.Directives
	i := slices.IndexFunc(connections, func(p connectionChoice) bool {
		d := ds[len(ds)-2]
		if p.genericUDP() {
			return d.Kind == "out-range" && d.Value == "n1-n1"
		}
		return d.Kind == "payload" && p.payload == d.Value
	})
	if i < 0 {
		return m, false
	}
	m.chooseConnection(i)
	m.ports = ds[0].Value
	m.audience = len(audiences) - 1
	if len(ds) > 3 {
		m.audience = slices.IndexFunc(audiences, func(a audienceChoice) bool { return a.kind == ds[1].Kind })
		if m.audience < 0 {
			return m, false
		}
		m.target = ds[1].Value
		if len(ds) > 4 {
			m.exclude = ds[2].Value
		}
	}
	action := ds[len(ds)-1]
	m.action = action.Value
	for _, p := range action.Params {
		switch p.Key {
		case "blob":
			m.blob = p.Value
		case "repeats":
			m.repeats = p.Value
		}
	}
	out, err := m.rules(2)
	return m, err == nil && reflect.DeepEqual(out, ds)
}

func readWizardBlocks(c domain.CustomStrategy) ([]wizardModel, bool) {
	var blocks []wizardModel
	start := 0
	for i := 0; i <= len(c.Directives); i++ {
		if i < len(c.Directives) {
			d := c.Directives[i]
			if d.Kind != "new" {
				continue
			}
			if d.Value != "" || len(d.Params) != 0 {
				return nil, false
			}
		}
		block, ok := readWizard(domain.CustomStrategy{Schema: c.Schema, Directives: c.Directives[start:i]})
		if !ok {
			return nil, false
		}
		blocks = append(blocks, block)
		start = i + 1
	}
	return blocks, true
}

func wizardDirectives(blocks []wizardModel) ([]domain.Directive, error) {
	var out []domain.Directive
	for i, b := range blocks {
		ds, err := b.rules(2)
		if err != nil {
			return nil, fmt.Errorf("Блок %d. %w", i+1, err)
		}
		if i > 0 {
			out = append(out, domain.Directive{Kind: "new"})
		}
		out = append(out, ds...)
	}
	if len(out) > 256 {
		return nil, fmt.Errorf("В стратегии больше 256 аргументов. Сократите число условий или блоков")
	}
	return out, nil
}
