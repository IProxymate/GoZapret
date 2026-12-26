package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/IProxymate/GoZapret/internal/domain"
)

func directiveFields(d *domain.Directive, blobs, lists []string, changed func()) fyne.CanvasObject {
	field := directiveValue(d, blobs, lists, changed)
	if title := directiveTitles[d.Kind]; title != "" {
		return container.NewVBox(widget.NewLabel(title), field)
	}
	return field
}

var directiveTitles = map[string]string{
	"name":                     "Название блока",
	"filter-l3":                "Версия IP",
	"filter-tcp":               "Порты TCP",
	"filter-udp":               "Порты UDP",
	"filter-l7":                "Протоколы приложений",
	"hostlist":                 "Домены из файла",
	"hostlist-exclude":         "Исключить домены из файла",
	"hostlist-domains":         "Домены вручную",
	"hostlist-exclude-domains": "Исключить домены вручную",
	"ipset":                    "IP-адреса и подсети из файла",
	"ipset-exclude":            "Исключить IP-адреса и подсети из файла",
	"ipset-ip":                 "IP-адреса и подсети вручную",
	"ipset-exclude-ip":         "Исключить IP-адреса и подсети вручную",
	"payload":                  "Содержимое пакета",
	"in-range":                 "Диапазон входящих пакетов",
	"out-range":                "Диапазон исходящих пакетов",
	"lua-desync":               "Действие и его параметры",
}

func directiveValue(d *domain.Directive, blobs, lists []string, changed func()) fyne.CanvasObject {
	update := func(value string) { d.Value = value; changed() }
	switch d.Kind {
	case "new":
		return container.NewHBox(widget.NewLabel("Начало следующего блока"), hoverHelp("Завершает текущий блок правил. В следующем блоке задайте собственные фильтры и действия."))
	case "lua-desync":
		return luaDirectiveFields(d, blobs, changed)
	case "hostlist", "hostlist-exclude", "ipset", "ipset-exclude":
		target := "доменов"
		if strings.HasPrefix(d.Kind, "ipset") {
			target = "адресов и подсетей"
		}
		action := "Ограничьте блок записями из файла."
		if strings.HasSuffix(d.Kind, "-exclude") {
			action = "Блок пропустит все записи из этого файла."
		}
		var files []string
		for _, name := range lists {
			if strings.HasSuffix(strings.ToLower(name), ".txt") {
				files = append(files, name)
			}
		}
		return directiveChoice(files, d.Value, action+" Выберите файл со списком "+target+" из папки lists. Если записей мало, их можно указать вручную отдельным фильтром.", update)
	case "filter-l3":
		return directiveChoice([]string{"ipv4", "ipv6"}, d.Value, "Ограничивает блок выбранной версией IP. Для обеих версий удалите этот фильтр.", update)
	}

	var placeholder, help string
	var options []string
	switch d.Kind {
	case "name":
		placeholder, help = "Название блока", "Короткое имя для различения блоков внутри стратегии."
	case "filter-tcp", "filter-udp":
		placeholder = "80,443,8000-8099"
		help = "Ограничивает блок соединениями " + strings.ToUpper(strings.TrimPrefix(d.Kind, "filter-")) + " на указанных портах. GoZapret автоматически добавит их в перехват Windows. Допустимы номера от 1 до 65535 и диапазоны через дефис."
	case "filter-l7":
		placeholder, help = "http,tls", "Если несколько приложений используют один порт, этот фильтр выбирает соединения по распознанному протоколу. Выберите один или введите несколько через запятую."
		options = []string{"http", "tls", "quic", "discord", "stun", "dns", "xmpp", "mtproto", "wireguard"}
	case "hostlist-domains", "hostlist-exclude-domains":
		placeholder, help = "example.org,example.net", "Введите доменные имена через запятую, без https:// и пути к странице. Для большого набора удобнее выбрать список из файла."
	case "ipset-ip", "ipset-exclude-ip":
		placeholder, help = "192.0.2.1,198.51.100.0/24", "Используйте этот фильтр для известных сетевых адресов. Укажите адреса или подсети через запятую. Например, 198.51.100.0/24 обозначает всю подсеть."
	case "payload":
		placeholder, help = "Тип данных", "Последующие действия сработают только для пакетов выбранного типа. Условие сохраняется до следующего payload или конца блока. Значение all снимает ограничение по типу."
		options = []string{"all", "known", "unknown", "empty", "http_req", "http_reply", "tls_client_hello", "tls_server_hello", "quic_initial", "discord_ip_discovery", "stun", "dns_query", "dns_response"}
	case "in-range", "out-range":
		direction := "входящих"
		if d.Kind == "out-range" {
			direction = "исходящих"
		}
		placeholder, help = "Например, n1-n3", "Для последующих действий задаёт диапазон "+direction+" пакетов. n1-n3 означает первые три пакета по счётчику движка. Значение a разрешает все, x отключает это направление."
	default:
		placeholder, help = "Значение", "Укажите значение параметра "+d.Kind+"."
	}
	if strings.Contains(d.Kind, "exclude") {
		help = "Блок пропустит указанные адреса. " + help
	}
	if len(options) == 0 {
		field := widget.NewEntry()
		field.SetPlaceHolder(placeholder)
		field.SetText(d.Value)
		field.OnChanged = update
		return container.NewBorder(nil, nil, nil, hoverHelp(help), field)
	}
	field := widget.NewSelectEntry(options)
	field.SetPlaceHolder(placeholder)
	field.SetText(d.Value)
	field.OnChanged = update
	return container.NewBorder(nil, nil, nil, hoverHelp(help), field)
}

func directiveChoice(values []string, current, help string, update func(string)) fyne.CanvasObject {
	choice := widget.NewSelect(values, nil)
	choice.PlaceHolder = "Выберите значение"
	if len(values) == 0 {
		choice.PlaceHolder = "Нет доступных значений"
	}
	if current != "" && !slices.Contains(values, current) {
		choice.Options = append(slices.Clone(values), current)
		help += " Текущее значение отсутствует в списке. Проверьте комплект ресурсов."
	}
	choice.SetSelected(current)
	choice.OnChanged = update
	return container.NewBorder(nil, nil, nil, hoverHelp(help), choice)
}

func actionLabel(name string) string {
	description := map[string]string{
		"fake":          "Отправить пакет с образцом",
		"multisplit":    "Разделить сообщение TCP",
		"multidisorder": "Изменить порядок частей TCP",
		"udplen":        "Изменить длину UDP-пакета",
		"drop":          "Отбросить пакет",
		"wsize":         "Изменить размер окна TCP",
		"rst":           "Отправить сброс TCP",
		"http_hostcase": "Изменить регистр заголовка Host",
		"http_domcase":  "Изменить регистр имени домена",
	}[name]
	if description == "" {
		return name
	}
	return name + " · " + description
}

func luaDirectiveFields(d *domain.Directive, blobs []string, changed func()) fyne.CanvasObject {
	functions := domain.LuaActions()
	labels := make([]string, len(functions))
	for i, name := range functions {
		labels[i] = actionLabel(name)
	}
	var refresh func()
	saved := map[string][]domain.Parameter{}
	function := directiveChoice(labels, actionLabel(d.Value), "При смене функции параметры заменяются. Чтобы вернуть прежние значения, выберите прежнюю функцию до перехода к другой строке.", func(value string) {
		index := slices.Index(labels, value)
		if index < 0 {
			return
		}
		value = functions[index]
		if d.Value == value {
			return
		}
		saved[d.Value] = d.Params
		*d = defaultAction(value)
		if params, ok := saved[value]; ok {
			d.Params = params
		}
		refresh()
		changed()
	})
	help := map[string]string{
		"blob":    "Выберите данные, которые использует функция. Список составлен по именам из blobs.lua и доступным файлам выбранного комплекта.",
		"repeats": "Сколько раз повторить отправку. Большее значение увеличивает объём трафика. Редактор принимает целые числа от 1 до 100.",
		"pos":     "Позиции внутри данных. Можно указать число или маркер, несколько позиций разделите запятыми.",
		"ip_id":   "Способ задания идентификатора IPv4.",
		"tcp_seq": "Смещение номера последовательности TCP. Допустимо отрицательное значение.",
		"tcp_ack": "Смещение номера подтверждения TCP. Допустимо отрицательное значение.",
		"wsize":   "Размер окна TCP в байтах.",
		"scale":   "Показатель масштабирования окна TCP.",
		"badsum":  "Флаг некорректной контрольной суммы. Чтобы включить флаг, оставьте значение пустым. Чтобы отключить, удалите строку.",
		"ip_ttl":  "Лимит переходов пакета IPv4 между маршрутизаторами.",
		"ip6_ttl": "Лимит переходов пакета IPv6 между маршрутизаторами.",
		"payload": "Ограничение по содержимому пакета для этой функции. Для нескольких действий используйте отдельное условие payload.",
	}
	keys := strings.Fields("blob repeats pos increment min max nofake4 ip_id tcp_seq tcp_ack wsize scale badsum ip_ttl ip6_ttl ip_autottl ip6_autottl ip6_flow tcp_ts tcp_flags tcp_win tcp_scale tcp_mss tcp_md5sig seqovl seqovl_pattern pattern host midhost strategy split len tls_mod tls_sni ipfrag_pos_tcp ipfrag_pos_udp dir offset from to mode payload method spelling fake hostcase badseq md5sig tcp_md5 tcp_ts_up optional nodrop ip6_hopbyhop ip6_destopt ip6_frag ip6_routing tcp_nots tcp_noack tcp_ack_flag tcp_noopt raw tls_rand tls_rndsni tls_dupsid")
	rows := container.NewVBox()
	refresh = func() {
		rows.RemoveAll()
		for i := range d.Params {
			p := &d.Params[i]
			key := widget.NewSelectEntry(keys)
			key.SetPlaceHolder("Параметр")
			key.SetText(p.Key)
			current := container.NewStack()
			renderValue := func() {
				message := help[p.Key]
				if message == "" {
					message = "Значение для выбранной функции. Для флага оставьте поле пустым."
				}
				setValue := func(value string) { p.Value = value; changed() }
				current.RemoveAll()
				if p.Key == "blob" {
					current.Add(directiveChoice(blobs, p.Value, message, setValue))
					return
				}
				value := widget.NewEntry()
				value.SetPlaceHolder("Значение")
				if p.Key == "repeats" {
					value.SetPlaceHolder("Целое число")
					value.Validator = func(text string) error {
						if n, err := strconv.Atoi(text); err != nil || n < 1 || n > 100 || strconv.Itoa(n) != text {
							return fmt.Errorf("укажите число от 1 до 100")
						}
						return nil
					}
				}
				value.SetText(p.Value)
				value.OnChanged = setValue
				current.Add(container.NewBorder(nil, nil, nil, hoverHelp(message), value))
			}
			renderValue()
			key.OnChanged = func(name string) {
				if p.Key == name {
					return
				}
				p.Key, p.Value = name, ""
				renderValue()
				changed()
			}
			remove := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
				d.Params = slices.Delete(d.Params, i, i+1)
				refresh()
				changed()
			})
			rows.Add(container.NewBorder(nil, nil, nil, remove, container.NewGridWithColumns(2, key, current)))
		}
	}
	refresh()
	add := widget.NewButtonWithIcon("Добавить параметр", theme.ContentAddIcon(), func() {
		d.Params = append(d.Params, domain.Parameter{})
		refresh()
		changed()
	})
	return container.NewVBox(function, wizardText("Слева выберите параметр, справа укажите значение. blob задаёт образец данных, repeats — число повторов, pos — позицию разделения."), rows, container.NewHBox(add))
}
