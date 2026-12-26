module yazdir

go 1.26.0

require (
	fyne.io/systray v0.0.0
	github.com/skip2/go-qrcode v0.0.0
	golang.org/x/sys v0.0.0
)

replace (
	fyne.io/systray => ./third_party/systray
	github.com/skip2/go-qrcode => ./third_party/go-qrcode
	golang.org/x/sys => ./third_party/sys
)
