package assistant

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"strings"
	"time"
)

// patientImages is the image display component (mockup): a gallery of one
// patient's imaging with a lightbox. The images are placeholders drawn here
// as SVG data URLs, so nothing is fetched from outside the node. Real images
// replace placeholderStudies with the patient's `files` rows (image/* mime),
// served as data URLs or through an authenticated file endpoint.
type patientImages struct{}

func (patientImages) Type() string { return "patient_images" }

func (patientImages) Description() string {
	return "Image viewer for one patient's imaging (X-ray, CT, ultrasound, MRI) with zoom. Use it when the user asks to see images or scans. The images are placeholders for now: say so."
}

var modalities = []string{"X-ray", "CT", "Ultrasound", "MRI"}

func (patientImages) Parameters() map[string]any {
	return object(map[string]any{
		"patient_id": patientIDParam,
		"modality":   map[string]any{"type": "string", "enum": modalities, "description": "Optional: only this modality"},
	})
}

// image is one picture of the gallery.
type image struct {
	Src      template.URL // data: URL, or a node URL once real files are wired
	Modality string
	Caption  string
	TakenAt  time.Time
}

type imagesView struct {
	Patient     Patient
	Age         int
	Images      []image
	Placeholder bool
}

func (patientImages) Build(ctx context.Context, env UIEnv, raw json.RawMessage) (View, error) {
	var args struct {
		Modality string `json:"modality"`
	}
	if err := decode(raw, &args); err != nil {
		return View{}, err
	}
	p, err := componentPatient(ctx, env, raw)
	if err != nil {
		return View{}, err
	}
	var imgs []image
	for _, img := range placeholderStudies(p, env.Now) {
		if args.Modality == "" || strings.EqualFold(img.Modality, args.Modality) {
			imgs = append(imgs, img)
		}
	}
	return View{
		Title:   "Imaging · " + p.Name(),
		Data:    imagesView{Patient: p, Age: p.Age(env.Now), Images: imgs, Placeholder: true},
		Sources: []Source{p.Source()},
	}, nil
}

// placeholderStudies makes a stable set of placeholder studies for p.
func placeholderStudies(p Patient, now time.Time) []image {
	day := func(d int) time.Time { return now.AddDate(0, 0, -d).Truncate(time.Hour) }
	studies := []struct {
		modality, caption string
		daysAgo           int
		draw              func() string
	}{
		{"X-ray", "Chest X-ray, PA view", 1, chestXray},
		{"CT", "CT head, axial, without contrast", 3, ctSlice},
		{"Ultrasound", "Abdominal ultrasound", 6, ultrasound},
		{"X-ray", "Chest X-ray, lateral view", 9, chestXray},
	}
	out := make([]image, len(studies))
	for i, s := range studies {
		out[i] = image{
			Src:      svgDataURL(s.draw(), s.modality, p.MRN),
			Modality: s.modality,
			Caption:  s.caption,
			TakenAt:  day(s.daysAgo),
		}
	}
	return out
}

// svgDataURL wraps a drawing in a labelled 320×240 SVG and encodes it as a data URL.
func svgDataURL(drawing, modality, mrn string) template.URL {
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 240" width="320" height="240">`+
		`<defs><radialGradient id="g" cx="50%%" cy="50%%" r="60%%"><stop offset="0" stop-color="#3a3d47"/><stop offset="1" stop-color="#0b0c10"/></radialGradient></defs>`+
		`<rect width="320" height="240" fill="url(#g)"/>%s`+
		`<text x="10" y="20" fill="#d8d8d8" font-family="monospace" font-size="11">%s · MRN %s</text>`+
		`<text x="310" y="232" fill="#a3a3a5" font-family="monospace" font-size="10" text-anchor="end">PLACEHOLDER</text></svg>`,
		drawing, html.EscapeString(modality), html.EscapeString(mrn))
	// The URL is built here from constants and escaped text, so it is trusted.
	return template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)))
}

func chestXray() string {
	return `<g fill="none" stroke="#e8e8e8" stroke-opacity=".55" stroke-width="2">` +
		`<path d="M160 40 L160 200"/>` +
		`<ellipse cx="118" cy="125" rx="42" ry="70" fill="#e8e8e8" fill-opacity=".10"/>` +
		`<ellipse cx="202" cy="125" rx="42" ry="70" fill="#e8e8e8" fill-opacity=".10"/>` +
		`<path d="M80 80 Q160 55 240 80 M76 105 Q160 80 244 105 M74 130 Q160 105 246 130 M76 155 Q160 130 244 155 M82 180 Q160 155 238 180"/>` +
		`<ellipse cx="172" cy="150" rx="26" ry="20" fill="#e8e8e8" fill-opacity=".18"/></g>`
}

func ctSlice() string {
	return `<g fill="none" stroke="#e8e8e8"><ellipse cx="160" cy="125" rx="85" ry="100" stroke-width="8" stroke-opacity=".7"/>` +
		`<ellipse cx="160" cy="125" rx="74" ry="89" fill="#e8e8e8" fill-opacity=".12" stroke-opacity=".2"/>` +
		`<path d="M160 45 L160 205" stroke-opacity=".25"/><ellipse cx="140" cy="120" rx="10" ry="22" stroke-opacity=".35"/>` +
		`<ellipse cx="180" cy="120" rx="10" ry="22" stroke-opacity=".35"/></g>`
}

func ultrasound() string {
	return `<path d="M160 30 L270 210 Q160 240 50 210 Z" fill="#e8e8e8" fill-opacity=".10"/>` +
		`<g fill="#e8e8e8" fill-opacity=".35"><ellipse cx="150" cy="140" rx="40" ry="24"/><ellipse cx="190" cy="175" rx="22" ry="12" fill-opacity=".2"/></g>` +
		`<ellipse cx="150" cy="140" rx="18" ry="10" fill="#0b0c10" fill-opacity=".8"/>`
}
