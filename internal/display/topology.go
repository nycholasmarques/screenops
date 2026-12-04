package display

// RawTopology is a diagnostic, lossless view of the CCD path and mode arrays
// (`screenops-cli topology`). It is not used for business decisions.
type RawTopology struct {
	SchemaVersion int       `json:"schemaVersion"`
	QueryFlags    []string  `json:"queryFlags"`
	Paths         []RawPath `json:"paths"`
	Modes         []RawMode `json:"modes"`
}

// RawPath mirrors DISPLAYCONFIG_PATH_INFO.
type RawPath struct {
	Index            int      `json:"index"`
	Active           bool     `json:"active"`
	Flags            uint32   `json:"flags"`
	SourceAdapter    string   `json:"sourceAdapter"`
	SourceID         uint32   `json:"sourceId"`
	SourceModeIndex  int      `json:"sourceModeIndex"` // -1 = none
	SourceStatus     uint32   `json:"sourceStatus"`
	TargetAdapter    string   `json:"targetAdapter"`
	TargetID         uint32   `json:"targetId"`
	TargetModeIndex  int      `json:"targetModeIndex"` // -1 = none
	OutputTechnology string   `json:"outputTechnology"`
	Rotation         int      `json:"rotation"` // degrees
	Scaling          string   `json:"scaling"`
	RefreshRate      Rational `json:"refreshRate"`
	ScanLineOrdering uint32   `json:"scanLineOrdering"`
	TargetAvailable  bool     `json:"targetAvailable"`
	TargetStatus     uint32   `json:"targetStatus"`
}

// RawMode mirrors DISPLAYCONFIG_MODE_INFO.
type RawMode struct {
	Index   int              `json:"index"`
	Type    string           `json:"type"` // source | target | desktopImage | unknown(n)
	ID      uint32           `json:"id"`
	Adapter string           `json:"adapter"`
	Source  *RawSourceMode   `json:"source,omitempty"`
	Target  *RawTargetMode   `json:"target,omitempty"`
	Desktop *RawDesktopImage `json:"desktopImage,omitempty"`
}

// RawSourceMode mirrors DISPLAYCONFIG_SOURCE_MODE.
type RawSourceMode struct {
	Width       uint32 `json:"width"`
	Height      uint32 `json:"height"`
	PixelFormat uint32 `json:"pixelFormat"`
	X           int32  `json:"x"`
	Y           int32  `json:"y"`
}

// RawTargetMode mirrors DISPLAYCONFIG_VIDEO_SIGNAL_INFO.
type RawTargetMode struct {
	PixelRate        uint64   `json:"pixelRate"`
	HSyncFreq        Rational `json:"hSyncFreq"`
	VSyncFreq        Rational `json:"vSyncFreq"`
	ActiveWidth      uint32   `json:"activeWidth"`
	ActiveHeight     uint32   `json:"activeHeight"`
	TotalWidth       uint32   `json:"totalWidth"`
	TotalHeight      uint32   `json:"totalHeight"`
	VideoStandard    uint32   `json:"videoStandard"`
	ScanLineOrdering uint32   `json:"scanLineOrdering"`
}

// RawDesktopImage mirrors DISPLAYCONFIG_DESKTOP_IMAGE_INFO.
type RawDesktopImage struct {
	PathSourceSize Size `json:"pathSourceSize"`
	Region         Rect `json:"region"`
	Clip           Rect `json:"clip"`
}
