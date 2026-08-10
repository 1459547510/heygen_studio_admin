package service

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// VideoModel is the public validation view for Sub2-facing requests.
// These are pure generative models (provider ids), not avatar/talking-head wrappers.
type VideoModel struct {
	Slug                      string
	Full                      string // HeyGen workflow provider id
	Resolutions               []string
	DefaultResolution         string
	MinDuration               int
	MaxDuration               int
	DefaultDuration           int
	DurationEnum              []int
	AspectRatios              []string
	DefaultAspect             string
	MaxPromptLength           int
	BootstrapCreditsPerSecond map[string]float64
}

// VideoRequest is the normalized internal request.
type VideoRequest struct {
	Prompt      string
	Model       string
	Resolution  string
	Duration    int
	AspectRatio string
	ImageURL    string
	EndFrameURL string
}

// Pure model catalog: HeyGen GenerateVideoNode providers.
// Default is Seedance Pro (sd2 path the pool is built around).
var catalog = []VideoModel{
	{
		Slug:              "seedance_2",
		Full:              "seedance_2",
		Resolutions:       []string{"720p", "1080p"},
		DefaultResolution: "720p",
		MinDuration:       4,
		MaxDuration:       15,
		DefaultDuration:   4,
		AspectRatios:      []string{"16:9", "9:16", "1:1"},
		DefaultAspect:     "16:9",
		MaxPromptLength:   10000,
		BootstrapCreditsPerSecond: map[string]float64{
			"720p":  4,
			"1080p": 8,
		},
	},
	{
		Slug:              "seedance_lite",
		Full:              "seedance_lite",
		Resolutions:       []string{"720p", "1080p"},
		DefaultResolution: "720p",
		MinDuration:       4,
		MaxDuration:       15,
		DefaultDuration:   4,
		AspectRatios:      []string{"16:9", "9:16", "1:1"},
		DefaultAspect:     "16:9",
		MaxPromptLength:   10000,
		BootstrapCreditsPerSecond: map[string]float64{
			"720p":  2,
			"1080p": 4,
		},
	},
	{
		Slug:              "veo_3_1",
		Full:              "veo_3_1",
		Resolutions:       []string{"720p", "1080p"},
		DefaultResolution: "720p",
		MinDuration:       4,
		MaxDuration:       15,
		DefaultDuration:   4,
		AspectRatios:      []string{"16:9", "9:16", "1:1"},
		DefaultAspect:     "16:9",
		MaxPromptLength:   10000,
		BootstrapCreditsPerSecond: map[string]float64{
			"720p":  5,
			"1080p": 10,
		},
	},
	{
		Slug:              "veo_3_1_fast",
		Full:              "veo_3_1_fast",
		Resolutions:       []string{"720p", "1080p"},
		DefaultResolution: "720p",
		MinDuration:       4,
		MaxDuration:       15,
		DefaultDuration:   4,
		AspectRatios:      []string{"16:9", "9:16", "1:1"},
		DefaultAspect:     "16:9",
		MaxPromptLength:   10000,
		BootstrapCreditsPerSecond: map[string]float64{
			"720p":  3,
			"1080p": 6,
		},
	},
	{
		Slug:              "kling_pro",
		Full:              "kling_pro",
		Resolutions:       []string{"720p", "1080p"},
		DefaultResolution: "720p",
		MinDuration:       4,
		MaxDuration:       15,
		DefaultDuration:   4,
		AspectRatios:      []string{"16:9", "9:16", "1:1"},
		DefaultAspect:     "16:9",
		MaxPromptLength:   10000,
		BootstrapCreditsPerSecond: map[string]float64{
			"720p":  4,
			"1080p": 8,
		},
	},
	{
		Slug:              "sora_v2",
		Full:              "sora_v2",
		Resolutions:       []string{"720p", "1080p"},
		DefaultResolution: "720p",
		MinDuration:       4,
		MaxDuration:       15,
		DefaultDuration:   4,
		AspectRatios:      []string{"16:9", "9:16", "1:1"},
		DefaultAspect:     "16:9",
		MaxPromptLength:   10000,
		BootstrapCreditsPerSecond: map[string]float64{
			"720p":  5,
			"1080p": 10,
		},
	},
	{
		Slug:              "runway_gen4",
		Full:              "runway_gen4",
		Resolutions:       []string{"720p", "1080p"},
		DefaultResolution: "720p",
		MinDuration:       4,
		MaxDuration:       15,
		DefaultDuration:   4,
		AspectRatios:      []string{"16:9", "9:16", "1:1"},
		DefaultAspect:     "16:9",
		MaxPromptLength:   10000,
		BootstrapCreditsPerSecond: map[string]float64{
			"720p":  4,
			"1080p": 8,
		},
	},
}

// aliases map public/friendly names -> provider id.
var aliases = map[string]string{
	"seedance":      "seedance_2",
	"seedance-2":    "seedance_2",
	"seedance2":     "seedance_2",
	"seedance_2":    "seedance_2",
	"seedance-2.0":  "seedance_2",
	"seedance2.0":   "seedance_2",
	"sd2":           "seedance_2",
	"seedance-pro":  "seedance_2",
	"seedance_pro":  "seedance_2",
	"seedance-lite": "seedance_lite",
	"veo":           "veo_3_1",
	"veo3.1":        "veo_3_1",
	"veo-3.1":       "veo_3_1",
	"veo3":          "veo3",
	"kling":         "kling_pro",
	"sora":          "sora_v2",
	"runway":        "runway_gen4",
	"default":       "seedance_2",
	"heygen":        "seedance_2",
}

// ListVideoModels builds the public catalog.
func ListVideoModels() []VideoModel {
	out := make([]VideoModel, 0, len(catalog))
	out = append(out, catalog...)
	return out
}

// LookupVideoModel resolves public slug or alias to a pure model.
func LookupVideoModel(slug string) *VideoModel {
	s := strings.ToLower(strings.TrimSpace(slug))
	if s == "" {
		return DefaultVideoModel()
	}
	if mapped, ok := aliases[s]; ok {
		s = mapped
	}
	// normalize dashes
	s = strings.ReplaceAll(s, "-", "_")
	for i := range catalog {
		if strings.EqualFold(catalog[i].Slug, s) || strings.EqualFold(catalog[i].Full, s) {
			m := catalog[i]
			return &m
		}
	}
	// unknown provider: pass-through as Full so http driver can still try it
	m := *DefaultVideoModel()
	m.Slug = strings.TrimSpace(slug)
	m.Full = strings.TrimSpace(slug)
	return &m
}

// DefaultVideoModel is Seedance Pro.
func DefaultVideoModel() *VideoModel {
	m := catalog[0]
	return &m
}

// NormalizeVideoRequest validates and fills defaults for pure model calls.
func NormalizeVideoRequest(req VideoRequest) (VideoRequest, error) {
	model := LookupVideoModel(req.Model)
	if model == nil {
		return VideoRequest{}, newPublicError(500, "no video model configured")
	}

	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return VideoRequest{}, newPublicError(400, "prompt is required")
	}
	if model.MaxPromptLength > 0 && utf8.RuneCountInString(prompt) > model.MaxPromptLength {
		return VideoRequest{}, newPublicError(400, fmt.Sprintf("prompt supports at most %d characters for %s", model.MaxPromptLength, model.Slug))
	}

	resolution := strings.TrimSpace(req.Resolution)
	if resolution == "" {
		resolution = model.DefaultResolution
	}
	if len(model.Resolutions) > 0 && resolution != "" && !containsFold(model.Resolutions, resolution) {
		return VideoRequest{}, newPublicError(400, fmt.Sprintf("unsupported resolution %q for %s", resolution, model.Full))
	}

	duration := req.Duration
	if duration == 0 {
		duration = model.DefaultDuration
	}
	if duration < model.MinDuration || duration > model.MaxDuration {
		return VideoRequest{}, newPublicError(400, fmt.Sprintf("unsupported duration %d for %s", duration, model.Full))
	}

	aspect := strings.TrimSpace(req.AspectRatio)
	if aspect == "" {
		aspect = model.DefaultAspect
	}
	if len(model.AspectRatios) > 0 && !containsFold(model.AspectRatios, aspect) {
		return VideoRequest{}, newPublicError(400, fmt.Sprintf("unsupported aspect_ratio %q for %s", aspect, model.Full))
	}

	imageURL := strings.TrimSpace(req.ImageURL)
	if imageURL != "" && !isAbsoluteHTTP(imageURL) {
		return VideoRequest{}, newPublicError(400, "image_url must be an absolute http(s) URL")
	}
	endURL := strings.TrimSpace(req.EndFrameURL)
	if endURL != "" && !isAbsoluteHTTP(endURL) {
		return VideoRequest{}, newPublicError(400, "end_frame_url must be an absolute http(s) URL")
	}

	return VideoRequest{
		Prompt:      prompt,
		Model:       model.Full,
		Resolution:  resolution,
		Duration:    duration,
		AspectRatio: aspect,
		ImageURL:    imageURL,
		EndFrameURL: endURL,
	}, nil
}

func containsFold(list []string, v string) bool {
	for _, item := range list {
		if strings.EqualFold(item, v) {
			return true
		}
	}
	return false
}
