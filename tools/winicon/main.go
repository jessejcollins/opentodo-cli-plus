// Command winicon gives otclip's Windows programs their icon: it draws
// docs/icon.svg at each size Windows uses and writes the resource files that
// go build links into otclip.exe (cmd/otclip/rsrc_windows_*.syso). Other
// systems' builds leave them out.
//
// Run it again after changing the icon, from this folder:
//
//	go run .
//
// It is a module of its own, so that otclip doesn't depend on what it uses.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"regexp"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"github.com/tc-hib/winres"
)

// sizes are the icon's sizes, in pixels: those Windows shows at the usual
// display scales, from the taskbar to Explorer's largest view.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

// arches are the Windows systems otclip is released for.
var arches = []winres.Arch{winres.ArchAMD64, winres.ArchARM64}

func main() {
	svgPath := flag.String("svg", "../../docs/icon.svg", "the icon")
	outDir := flag.String("out", "../../cmd/otclip", "where the resource files go")
	preview := flag.String("preview", "", "also write each size to this folder as icon-<size>.png, to look at")
	flag.Parse()

	src, err := os.ReadFile(*svgPath)
	if err != nil {
		log.Fatal(err)
	}
	var images []image.Image
	for _, size := range sizes {
		img, err := draw(src, size)
		if err != nil {
			log.Fatal(err)
		}
		images = append(images, img)
	}
	if *preview != "" {
		for i, img := range images {
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				log.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(*preview, fmt.Sprintf("icon-%d.png", sizes[i])), buf.Bytes(), 0o644); err != nil {
				log.Fatal(err)
			}
		}
	}

	icon, err := winres.NewIconFromImages(images)
	if err != nil {
		log.Fatal(err)
	}
	var rs winres.ResourceSet
	if err := rs.SetIcon(winres.Name("APP"), icon); err != nil {
		log.Fatal(err)
	}
	for _, arch := range arches {
		path := filepath.Join(*outDir, "rsrc_windows_"+string(arch)+".syso")
		var buf bytes.Buffer
		if err := rs.WriteObject(&buf, arch); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Println("wrote", path)
	}
}

// rectWithoutRY is a rect element that rounds its corners with rx alone.
var rectWithoutRY = regexp.MustCompile(`<rect\b[^>]*?\brx="([^"]*)"[^>]*?/?>`)

// draw renders the SVG src as a size × size image.
//
// It works around two things oksvg gets wrong: a rect with rx and no ry has
// square corners (SVG rounds them by rx both ways), and a line keeps its
// width in pixels instead of growing with the icon.
func draw(src []byte, size int) (image.Image, error) {
	src = rectWithoutRY.ReplaceAllFunc(src, func(rect []byte) []byte {
		if bytes.Contains(rect, []byte(" ry=")) {
			return rect
		}
		rx := rectWithoutRY.FindSubmatch(rect)[1]
		return bytes.Replace(rect, []byte("<rect"), []byte(`<rect ry="`+string(rx)+`"`), 1)
	})
	icon, err := oksvg.ReadIconStream(bytes.NewReader(src), oksvg.StrictErrorMode)
	if err != nil {
		return nil, fmt.Errorf("reading the icon: %w", err)
	}
	if icon.ViewBox.W != icon.ViewBox.H {
		return nil, fmt.Errorf("the icon is %v × %v: it must be square", icon.ViewBox.W, icon.ViewBox.H)
	}
	scale := float64(size) / icon.ViewBox.W
	for i := range icon.SVGPaths {
		icon.SVGPaths[i].LineWidth *= scale
	}
	icon.SetTarget(0, 0, float64(size), float64(size))
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	scanner := rasterx.NewScannerGV(size, size, img, img.Bounds())
	icon.Draw(rasterx.NewDasher(size, size, scanner), 1)
	return img, nil
}
