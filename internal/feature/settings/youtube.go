//go:build !board_biscuit

package settings

import (
	"sync"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/menu"
	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/media/cast/protocols/webreceiver"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/feature/localvideo"
	"github.com/ygelfand/echolocal/internal/feature/shell"
)

func youtubeText(key string) string {
	all := map[string]map[string]string{
		"en": {
			"checking_hint":  "Please wait briefly; a result follows within 25 seconds. Your sign-in remains saved.",
			"status_unknown": "YouTube could not confirm the sign-in status. Check the connection again; your saved sign-in is unchanged.",

			"no_code":        "YouTube did not provide an activation code. Try signing in again.",
			"load_failed":    "YouTube did not finish loading. Check the network and try again.",
			"browser_failed": "The YouTube browser connection failed. Try again.",

			"checking":     "Checking sign-in status…",
			"disconnected": "Not connected",
			"linking":      "Waiting for Google confirmation",
			"connected":    "Connected",
			"expired":      "Code expired — try again",
			"error":        "Connection failed",
			"status":       "Connection",
			"premium":      "Premium active",
			"code":         "Activation code",
			"connect":      "Sign in / try again",
			"refresh":      "Check connection",
			"cancel":       "Cancel sign-in",
			"disconnect":   "Sign out on this device",
			"confirm":      "Remove this device’s local YouTube session and consent data? Playback stops. Your Google account and subscription are unchanged; remote authorization is not revoked.",
			"remove":       "Sign out",
			"back":         "Cancel",
		},
		"de": {
			"checking_hint":  "Bitte kurz warten – innerhalb von 25 Sekunden folgt ein Ergebnis. Deine Anmeldung bleibt gespeichert.",
			"status_unknown": "YouTube konnte den Anmeldestatus nicht bestätigen. Verbindung erneut prüfen; deine Anmeldung bleibt gespeichert.",

			"no_code":        "YouTube hat keinen Aktivierungscode geliefert. Anmeldung erneut versuchen.",
			"load_failed":    "YouTube wurde nicht geladen. Netzwerk prüfen und erneut versuchen.",
			"browser_failed": "Die YouTube-Browserverbindung ist fehlgeschlagen. Erneut versuchen.",

			"checking":     "Anmeldestatus wird geprüft…",
			"disconnected": "Nicht verbunden",
			"linking":      "Warte auf Google-Bestätigung",
			"connected":    "Verbunden",
			"expired":      "Code abgelaufen — erneut versuchen",
			"error":        "Verbindung fehlgeschlagen",
			"status":       "Verbindung",
			"premium":      "Premium aktiv",
			"code":         "Aktivierungscode",
			"connect":      "Anmelden / erneut versuchen",
			"refresh":      "Verbindung prüfen",
			"cancel":       "Anmeldung abbrechen",
			"disconnect":   "Auf diesem Gerät abmelden",
			"confirm":      "Lokale YouTube-Sitzung und Einwilligungsdaten auf diesem Gerät entfernen? Wiedergabe stoppt. Google-Konto und Abo bleiben unverändert; die Freigabe bei Google wird nicht widerrufen.",
			"remove":       "Abmelden",
			"back":         "Abbrechen",
		},
		"it": {
			"checking_hint":  "Attendi: il risultato arriva entro 25 secondi. Il tuo accesso resta salvato.",
			"status_unknown": "YouTube non ha confermato lo stato di accesso. Controlla di nuovo; il tuo accesso resta salvato.",

			"no_code":        "YouTube non ha fornito un codice. Riprova ad accedere.",
			"load_failed":    "YouTube non si è caricato. Controlla la rete e riprova.",
			"browser_failed": "Connessione al browser YouTube non riuscita. Riprova.",

			"checking":     "Verifica connessione…",
			"disconnected": "Non connesso",
			"linking":      "In attesa di conferma Google",
			"connected":    "Connesso",
			"expired":      "Codice scaduto — riprova",
			"error":        "Connessione non riuscita",
			"status":       "Connessione",
			"premium":      "Premium attivo",
			"code":         "Codice di attivazione",
			"connect":      "Accedi / riprova",
			"refresh":      "Verifica connessione",
			"cancel":       "Annulla accesso",
			"disconnect":   "Esci da questo dispositivo",
			"confirm":      "Rimuovere sessione YouTube e consenso locali? La riproduzione si ferma. Account e abbonamento Google invariati; autorizzazione remota non revocata.",
			"remove":       "Esci",
			"back":         "Annulla",
		},
		"vi": {
			"checking_hint":  "Vui lòng đợi; kết quả sẽ có trong 25 giây. Phiên đăng nhập vẫn được lưu.",
			"status_unknown": "YouTube chưa xác nhận được trạng thái đăng nhập. Hãy kiểm tra lại; phiên đăng nhập vẫn được lưu.",

			"no_code":        "YouTube không cung cấp mã kích hoạt. Hãy thử đăng nhập lại.",
			"load_failed":    "YouTube chưa tải xong. Kiểm tra mạng và thử lại.",
			"browser_failed": "Kết nối trình duyệt YouTube thất bại. Hãy thử lại.",

			"checking":     "Đang kiểm tra…",
			"disconnected": "Chưa kết nối",
			"linking":      "Đang chờ Google xác nhận",
			"connected":    "Đã kết nối",
			"expired":      "Mã hết hạn — thử lại",
			"error":        "Kết nối thất bại",
			"status":       "Kết nối",
			"premium":      "Premium đang hoạt động",
			"code":         "Mã kích hoạt",
			"connect":      "Đăng nhập / thử lại",
			"refresh":      "Kiểm tra kết nối",
			"cancel":       "Hủy đăng nhập",
			"disconnect":   "Đăng xuất trên thiết bị này",
			"confirm":      "Xóa phiên YouTube và dữ liệu đồng ý cục bộ? Phát sẽ dừng. Tài khoản và gói Google không thay đổi; quyền từ xa không bị thu hồi.",
			"remove":       "Đăng xuất",
			"back":         "Hủy",
		},
	}
	lang := say.Chosen()
	if all[lang] == nil {
		lang = "en"
	}
	return all[lang][key]
}

// Render only bounded, localized failure categories, never browser details.
func youtubeFailureText(message string) string {
	switch message {
	case "YouTube sign-in status could not be confirmed. Check again; your saved sign-in is unchanged.":
		return youtubeText("status_unknown")
	case "No activation code received. Try again.":
		return youtubeText("no_code")
	case "YouTube could not load. Check the network and try again.",
		"YouTube did not respond. Try again.",
		"YouTube did not finish loading. Try again.":
		return youtubeText("load_failed")
	case "Could not open the YouTube connection. Try again.",
		"Could not open YouTube. Try again.",
		"YouTube connection interrupted. Try again.":
		return youtubeText("browser_failed")
	default:
		return youtubeText("connect")
	}
}

var youtubeListen sync.Once

func youtubePage() *sharedshell.Page {
	a := localvideo.Account()
	youtubeListen.Do(
		func() { a.Changed.Listen(func(webreceiver.YouTubeConnection) { shell.Get().Redraw() }) },
	)
	command := func(action string) { _ = a.Command(action); shell.Get().Redraw() }
	return &sharedshell.Page{
		Title: "YouTube",
		Build: func() ([]menu.Row, []func(int)) {
			s := a.Snapshot()
			hint := ""
			if s.State == "checking" {
				hint = youtubeText("checking_hint")
			}
			rows := []menu.Row{
				{
					Label: youtubeText("status"),
					Value: youtubeText(s.State),
					Hint:  hint,
					Kind:  menu.Plain,
				},
			}
			if s.Premium {
				rows = append(rows, menu.Row{Label: youtubeText("premium"), Kind: menu.Plain})
			}
			if s.Code != "" {
				rows = append(
					rows,
					menu.Row{Label: youtubeText("code"), Value: s.Code, Kind: menu.Plain},
					menu.Row{
						Label:   "yt.be/activate",
						Kind:    menu.Plain,
						Preview: youtubeActivationQR{},
					},
				)
			}
			if s.Error != "" {
				rows = append(
					rows,
					menu.Row{
						Label: youtubeText("error"),
						Hint:  youtubeFailureText(s.Error),
						Kind:  menu.Plain,
					},
				)
			}
			taps := make([]func(int), len(rows))
			if s.State != "connected" && s.State != "checking" {
				rows = append(
					rows,
					menu.Row{
						Label: youtubeText("connect"),
						Kind:  menu.Plain,
					},
				)
				taps = append(taps, func(int) { command("connect") })
			}
			if s.State == "linking" {
				rows = append(rows, menu.Row{Label: youtubeText("cancel"), Kind: menu.Plain})
				taps = append(taps, func(int) { command("cancel") })
			}
			return rows, taps
		},
		Actions: []sharedshell.Action{
			{
				Label:     youtubeText("refresh"),
				MinHeight: 64,
				Role:      sharedshell.Plain,
				Do:        func() { command("refresh") },
			},
			{Label: youtubeText("disconnect"), MinHeight: 64, Role: sharedshell.Danger, Do: func() {
				shell.Get().
					Push(&sharedshell.Page{Title: youtubeText("disconnect"), Build: func() ([]menu.Row, []func(int)) {
						return []menu.Row{
							{Label: youtubeText("confirm"), Kind: menu.Plain},
						}, []func(int){
							nil,
						}
					},
						Actions: []sharedshell.Action{
							{
								Label:     youtubeText("back"),
								MinHeight: 64,
								Do:        func() { shell.Get().Pop() },
							},
							{
								Label:     youtubeText("remove"),
								MinHeight: 64,
								Role:      sharedshell.Danger,
								Do:        func() { command("disconnect"); shell.Get().Pop() },
							},
						},
					})
			}},
		},
	}
}

// youtubeActivationQR contains only the public activation website, never the code.
type youtubeActivationQR struct{}

func (youtubeActivationQR) View(_ *gogui.Window, _, _ float32) gogui.View {
	return widgets.QR("https://yt.be/activate", 144, 144)
}
