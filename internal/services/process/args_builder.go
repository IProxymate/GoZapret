package process

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/IProxymate/GoZapret/internal/domain"
)

// ConfigManager интерфейс для работы с конфигурацией
type ConfigManager interface {
	GetEngineOptions() domain.EngineOptions
	GetExtraListPath() string
	GetExcludeListPath() string
	GetHostsDir() string
	GetWorkingDir() string
}

// ArgsBuilder отвечает за построение аргументов командной строки
type ArgsBuilder struct {
	configManager ConfigManager
}

// NewArgsBuilder создает новый построитель аргументов
func NewArgsBuilder(configManager ConfigManager) *ArgsBuilder {
	return &ArgsBuilder{
		configManager: configManager,
	}
}

// Build строит финальные аргументы для запуска winws
func (b *ArgsBuilder) Build(parsedArgs []string, workDir string, gameFilterMode domain.GameFilterMode) []string {
	o := domain.EngineOptions{}.Defaults()
	if b.configManager != nil {
		o = b.configManager.GetEngineOptions()
	}
	tcp, udp := "12", "12"
	if gameFilterMode.TCPEnabled() {
		tcp = o.TCP
	}
	if gameFilterMode.UDPEnabled() {
		udp = o.UDP
	}
	options, profile := youtubeArguments(o.YoutubeWS)
	raw := strings.NewReplacer("%YoutubeWSOptions%", options, "%YoutubeWSProfile%", profile, "%GameFilterTCP%", tcp, "%GameFilterUDP%", udp).Replace(strings.Join(parsedArgs, " "))
	root := filepath.Dir(workDir)
	paths := strings.NewReplacer("%BIN%", workDir+string(filepath.Separator), "%LUA%", filepath.Join(root, "lua")+string(filepath.Separator), "%LISTS%", filepath.Join(root, "lists")+string(filepath.Separator))
	var result []string
	for _, arg := range b.parseQuotedArgs(raw) {
		arg = paths.Replace(arg)
		result = append(result, arg)
		if b.configManager == nil {
			continue
		}
		var user string
		switch {
		case strings.HasPrefix(arg, "--ipset-exclude=") && filepath.Base(strings.TrimPrefix(arg, "--ipset-exclude=")) == "ipset-exclude-user.txt":
			user = filepath.Join(b.configManager.GetHostsDir(), "ipset-exclusions.txt")
		case strings.HasPrefix(arg, "--hostlist=") && filepath.Base(strings.TrimPrefix(arg, "--hostlist=")) == "list-general-user.txt":
			user = b.configManager.GetExtraListPath()
		case strings.HasPrefix(arg, "--hostlist-exclude=") && filepath.Base(strings.TrimPrefix(arg, "--hostlist-exclude=")) == "list-exclude-user.txt":
			user = b.configManager.GetExcludeListPath()
		}
		if user != "" {
			if st, err := os.Stat(user); err == nil && st.Size() > 0 {
				flag, _, _ := strings.Cut(arg, "=")
				result = append(result, flag+"="+user)
			}
		}
	}
	return result
}

func youtubeArguments(mode string) (string, string) {
	if mode == "disabled" {
		return "", ""
	}
	opts := `--wf-tcp-empty=1 --ipcache-hostname=1 --lua-init=@"%LUA%wssize-compensate.lua" --lua-init=@"%LUA%wssize-retry.lua"`
	action := "--lua-desync=multidisorder:pos=1,midsld-1:ip_id=zero"
	switch mode {
	case "ws-disorder2":
		action = "--lua-desync=multidisorder:pos=1,sld+2,midsld+2,endhost-3:ip_id=zero"
	case "ws-fake":
		opts += " --blob=gz:0x00000000"
		action = "--lua-desync=fake:blob=gz:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=5 --lua-desync=multidisorder:pos=1,midsld:ip_id=zero"
	}
	return opts, "--name=GooglevideoWS --filter-tcp=443 --hostlist-domains=googlevideo.com --payload=all --in-range=-s1 --lua-desync=wssize_first_retry --lua-desync=wssize_compensate --in-range=x --lua-desync=wssize:wsize=1:scale=1 --payload=tls_client_hello " + action + " --new"
}

// parseQuotedArgs парсит строку аргументов с учётом кавычек
func (b *ArgsBuilder) parseQuotedArgs(argsStr string) []string {
	var args []string
	var currentArg strings.Builder
	inQuotes := false

	for i := 0; i < len(argsStr); i++ {
		char := argsStr[i]

		if char == '"' {
			inQuotes = !inQuotes
			continue
		}

		if char == ' ' && !inQuotes {
			if currentArg.Len() > 0 {
				args = append(args, currentArg.String())
				currentArg.Reset()
			}
			continue
		}

		currentArg.WriteByte(char)
	}

	if currentArg.Len() > 0 {
		args = append(args, currentArg.String())
	}

	return args
}
