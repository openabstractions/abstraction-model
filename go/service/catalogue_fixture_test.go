package service

import "context"

// qwenOffers are the llama.cpp package's chat offers with their memory facts.
func qwenOffers() []Offer {
	hf := func(name, digest string, size int64) []OfferFile {
		return []OfferFile{{Name: name, Digest: digest, Size: size, Scheme: "https", Locator: "https://example.invalid/" + name}}
	}
	return []Offer{
		{Model: "Qwen4-35B-A3B", Title: "Qwen4 35B", License: "Apache-2.0", Chat: true,
			Files:      hf("Qwen4-35B-A3B-Q4_K_M.gguf", "sha256:f471cd0986419792f35f7f8459f710490375c91eec7960a3a72bbde8fd50b88b", rungOneBytes),
			MaxContext: 262144, KVBytesPerToken: 23936, ConversationSlots: 2, BaseBytes: rungOneStartupResidual},
		{Model: "Qwen4-35B-A3B-Heretic", Title: "Qwen4 35B Heretic", License: "Apache-2.0", Chat: true, BaseModel: "Qwen4-35B-A3B",
			Files:      hf("Qwen4-35B-A3B-Heretic-Q4_K_M.gguf", "sha256:412000bbbca3f164ba0912a88ee0b6e24758221f40274ca7c73871738c2276d5", 36007915232),
			MaxContext: 262144, KVBytesPerToken: 21760, ConversationSlots: 2, BaseBytes: rungOneStartupResidual},
		{Model: "Qwen3.6-35B-A3B", Title: "Qwen3.6 35B", License: "Apache-2.0", Chat: true,
			Files:      hf("Qwen3.6-35B-A3B-UD-Q4_K_XL.gguf", "sha256:55983c5a75a1ab969824077b3bb3de4146e82a9234072b48ad4e8f92ad3fe9f1", qwen36Bytes),
			MaxContext: 262144, KVBytesPerToken: 22528, ConversationSlots: 2, BaseBytes: qwen36StartupResidual},
	}
}

func fixtureCatalogue() Catalogue { return NewCatalogue("llama.cpp-vulkan", "b1", qwenOffers()) }

func fitSources(pool int64, served ...ServedFamily) CatalogSources {
	return CatalogSources{
		Catalogue: func(context.Context) (Catalogue, error) { return fixtureCatalogue(), nil },
		Pool:      func(context.Context) (int64, error) { return pool, nil },
		Served:    func(context.Context, string) ([]ServedFamily, error) { return served, nil },
	}
}
