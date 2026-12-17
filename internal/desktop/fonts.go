package desktop

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

const (
	fontPixel = "Departure Mono"
	fontMono  = "IBM Plex Mono"
)

//go:embed fonts/DepartureMono-Regular.otf
var departureMonoOTF []byte

//go:embed fonts/IBMPlexMono-Regular.ttf
var ibmPlexMonoRegularTTF []byte

//go:embed fonts/IBMPlexMono-SemiBold.ttf
var ibmPlexMonoSemiBoldTTF []byte

func init() {
	_ = ui.RegisterFont(departureMonoOTF, fontPixel)
	_ = ui.RegisterFont(ibmPlexMonoRegularTTF, fontMono)
	_ = ui.RegisterFont(ibmPlexMonoSemiBoldTTF, fontMono)
}
