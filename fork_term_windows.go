//go:build windows

package main

import "net/http"

// The pxi terminal needs Unix pseudo-terminals; on Windows it is off.
func (s *Server) registerPxiTermRoutes() {}

// The Claude panel uses Unix process groups; on Windows it is off.
func (s *Server) registerPxiClaudeRoutes() {}

// No IDE bridge without the Claude panel.
func pxiIDEStop() {}

// pxiHarnessEnv: Claude accounts are not looked up on Windows.
func pxiHarnessEnv(name, root, tid string) []string { return nil }

// SSH remotes use ssh connection sharing, which Windows' OpenSSH lacks.
func pxiIsRemotePath(string) bool                                        { return false }
func (s *Server) handlePxiRemoteFile(http.ResponseWriter, *http.Request) {}

// Scratch notes (fork_scratch.go) are for the Mac app; on Windows they are off.
func pxiIsScratchPath(string) bool                                        { return false }
func (s *Server) handlePxiScratchFile(http.ResponseWriter, *http.Request) {}
func handlePxiScratchRaw(http.ResponseWriter, *http.Request)              {}
func pxiScratchSave(http.ResponseWriter, *http.Request, fileSaveRequest)  {}
func (s *Server) handlePxiScratch(w http.ResponseWriter, r *http.Request) {
	fail(w, http.StatusNotFound, "scratch notes are not available on Windows")
}
