package speechtools

import "github.com/daemonx666/omnikit/internal/models"

type whisperModel struct {
	id, file, sha  string
	size           int64
	zh, en         string // name
	zhDesc, enDesc string
	recommended    bool
}

const hfBase = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"

// whisperModels are ggml models from github.com/ggml-org/whisper.cpp (MIT), hosted on Hugging Face.
var whisperModels = []whisperModel{
	{"whisper-tiny-q5_1", "ggml-tiny-q5_1.bin", "818710568da3ca15689e31a743197b520007872ff9576237bda97bd1b469c3d7", 32152673,
		"Tiny（量化）", "Tiny (quantized)",
		"最快、体积最小，准确率一般，适合快速试听或清晰的英语。多语言。",
		"Fastest and smallest, modest accuracy; good for quick drafts and clear English. Multilingual.", false},
	{"whisper-base-q5_1", "ggml-base-q5_1.bin", "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898", 59707625,
		"Base（量化）", "Base (quantized)",
		"很快，准确率尚可；中文容易出错。多语言。",
		"Very fast, acceptable accuracy; weaker on Chinese. Multilingual.", false},
	{"whisper-small-q5_1", "ggml-small-q5_1.bin", "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb", 190085487,
		"Small（量化）", "Small (quantized)",
		"速度与质量的折中，中英文基本可用，体积较小。多语言。",
		"Balanced speed and quality; usable for Chinese and English at a small size. Multilingual.", false},
	{"whisper-small", "ggml-small.bin", "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b", 487601967,
		"Small（完整精度）", "Small (full precision)",
		"比量化版略准，体积约 2.5 倍。多语言。",
		"Slightly more accurate than the quantized one, about 2.5x the size. Multilingual.", false},
	{"whisper-medium-q5_0", "ggml-medium-q5_0.bin", "19fea4b380c3a618ec4723c3eef2eb785ffba0d0538cf43f8f235e7b3b34220f", 539212467,
		"Medium（量化）", "Medium (quantized)",
		"质量较高但较慢；多数情况下 Large v3 Turbo 更快更准。多语言。",
		"Higher quality but slow; Large v3 Turbo is usually faster and better. Multilingual.", false},
	{"whisper-large-v3-turbo-q5_0", "ggml-large-v3-turbo-q5_0.bin", "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2", 574041195,
		"Large v3 Turbo（量化）", "Large v3 Turbo (quantized)",
		"推荐：接近 Large 的准确率，速度接近 Small，中文、英文和多语言都表现好。多语言。",
		"Recommended: close to Large accuracy at near-Small speed; strong for Chinese, English and other languages. Multilingual.", true},
	{"whisper-large-v3-turbo", "ggml-large-v3-turbo.bin", "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69", 1624555275,
		"Large v3 Turbo（完整精度）", "Large v3 Turbo (full precision)",
		"最高质量之一，体积较大，需要较多内存。多语言。",
		"Among the best quality; large file and more memory. Multilingual.", false},
}

func registerModels() {
	for _, m := range whisperModels {
		models.Register(models.Model{
			ID: m.id, Group: "whisper", Tools: []string{ToolSpeechToText, ToolSubtitles},
			Name:        map[string]string{"zh-CN": m.zh, "en": m.en},
			Description: map[string]string{"zh-CN": m.zhDesc, "en": m.enDesc},
			URL:         hfBase + m.file, SHA256: m.sha, Size: m.size, File: m.file,
			License: "MIT", LicenseURL: "https://github.com/ggml-org/whisper.cpp/blob/master/LICENSE",
			Source: "https://github.com/ggml-org/whisper.cpp", Recommended: m.recommended,
		})
	}
}
