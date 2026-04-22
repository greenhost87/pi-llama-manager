package manager

type runtimeConfig struct {
	modelDir         string
	manifestPath     string
	serverDir        string
	serverBin        string
	piAgentDir       string
	piModelsPath     string
	generatedINIPath string
	managedStatePath string
}

type manifestFile struct {
	Models []manifestModel `yaml:"models"`
}

type manifestModel struct {
	Model         string  `yaml:"model"`
	CtxSize       []int   `yaml:"ctx-size"`
	NGPULayers    *int    `yaml:"n-gpu-layers,omitempty"`
	ChatTemplate  *string `yaml:"chat-template,omitempty"`
	Jinja         *bool   `yaml:"jinja,omitempty"`
	LoadOnStartup *bool   `yaml:"load-on-startup,omitempty"`
}

type generatedEntry struct {
	ID                string
	CtxSize           int
	RawTokens         []string
	DisplayTokenCount int
	DisplayName       string
}

type piModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type generatedConfig struct {
	Preset     string
	PIModels   []piModel
	ManagedIDs []string
}

type managedState struct {
	ManagedIDs []string `json:"managed_ids"`
}
