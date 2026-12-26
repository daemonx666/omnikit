package cliptools

// Capability is evaluated without reading the clipboard or launching a process.
var nativeSupported = linuxBackend() != ""
