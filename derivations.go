package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

type NixDrvResponse struct {
	Derivations map[string]Derivation `json:"derivations"`
	// Version     int                   `json:"version"`
}

type Derivation struct {
	// Args            []string          `json:"args"`
	// Builder         string            `json:"builder"`
	// Env             map[string]string `json:"env"`
	Inputs  Inputs            `json:"inputs"`
	Name    string            `json:"name"`
	Outputs map[string]Output `json:"outputs"`
	// System          string            `json:"system"`
	// Version         int               `json:"version"`
	// StructuredAttrs map[string]any    `json:"structuredAttrs,omitempty"`
}

type Inputs struct {
	Drvs map[string]InputDrvInfo `json:"drvs"`
	// Srcs []string                `json:"srcs"`
}

type InputDrvInfo struct {
	// DynamicOutputs map[string]string `json:"dynamicOutputs"`
	Outputs []string `json:"outputs"`
}

type Output struct {
	Path   string `json:"path,omitempty"`   // Populated for regular built outputs
	Hash   string `json:"hash,omitempty"`   // Populated for fixed-output derivations (FODs)
	Method string `json:"method,omitempty"` // e.g., "flat" or "recursive"
}

type DrvData struct {
	name       string
	isInStore  bool
	isInCaches bool
	size       string
	drvPath    string
	inputs     map[string][]string
	output     string
}

func GetDrvPath(flags flags) (string, error) {
	var cmd *exec.Cmd
	if flags.isFlake {
		if flags.isSystem {
			cmd = exec.Command("nix", "eval", "--raw", flags.target+".config.system.build.toplevel.drvPath")
		} else {
			cmd = exec.Command("nix", "eval", "--raw", flags.target+".drvPath")
		}
	} else {
		if flags.isSystem {
			cmd = exec.Command("nix-instantiate", "<nixpkgs/nixos>", "-A", "system", "-I", "nixos-config="+flags.target)
		} else {
			cmd = exec.Command("nix-instantiate", "-E", "with import <nixpkgs> {}; callPackage "+flags.target+" {}")
		}
	}
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to intstantiate nix code: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

func EvaluateDrv(drvPath, output string, flags flags) (*DrvData, error) {
	drv, err := MakeDrvStructure(drvPath)
	if err != nil {
		return nil, fmt.Errorf("error making derivation structure of (%s): %w", drvPath, err)
	}

	drvData := DrvData{
		name:       drv.Name,
		drvPath:    drvPath,
		output:     output,
		isInStore:  false,
		isInCaches: false,
		inputs:     make(map[string][]string),
	}

	// Safely check output path
	if outObj, ok := drv.Outputs[output]; ok && outObj.Path != "" {
		if IsOutputInStore(outObj.Path) {
			drvData.isInStore = true
		} else if size, err := outputCacheSize(outObj.Path, flags); err == nil {
			drvData.isInCaches = true
			drvData.size = size
		}
	}

	// Ensure input paths include /nix/store/ prefix
	for derivation, info := range drv.Inputs.Drvs {
		fullInputPath := derivation
		if !strings.HasPrefix(fullInputPath, "/nix/store/") {
			fullInputPath = "/nix/store/" + derivation
		}
		drvData.inputs[fullInputPath] = info.Outputs
	}

	return &drvData, nil
}

func MakeDrvStructure(drvPath string) (Derivation, error) {
	cmd := exec.Command("nix", "derivation", "show", drvPath)
	jsonData, err := cmd.Output()
	if err != nil {
		return Derivation{}, fmt.Errorf("error running nix derivation show command: %w", err)
	}

	var drvMap NixDrvResponse
	err = json.Unmarshal(jsonData, &drvMap)
	if err != nil {
		return Derivation{}, fmt.Errorf("error unmarshalling derivation json data: %w", err)
	}

	return drvMap.Derivations[drvPath[11:]], nil
}

func IsOutputInStore(outPath string) bool {
	cmd := exec.Command("nix", "path-info", "/nix/store/"+outPath)
	_, err := cmd.Output()
	if err != nil {
		return false
	}
	return true
}

func outputCacheSize(outPath string, flags flags) (string, error) {
	cmd := exec.Command("nix", "build", "--dry-run", "/nix/store/"+outPath,
		"--option", "substituters", flags.caches,
		"--option", "trusted-public-keys", flags.publicKeys)

	pipe, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("error creating pipe: %w", err)
	}

	// You must start the command before reading from the pipe
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("error starting command: %w", err)
	}

	outputBytes, err := io.ReadAll(pipe)
	if err != nil {
		return "", fmt.Errorf("error reading command output: %w", err)
	}

	// Wait for the command to finish execution
	if err := cmd.Wait(); err != nil {
		return "", fmt.Errorf("command finished with error: %w", err)
	}

	outputString := string(outputBytes)

	start := strings.Index(outputString, "(")
	end := strings.Index(outputString, ")")

	if start != -1 && end > start {
		return outputString[start : end+1], nil
	} else {
		return "", fmt.Errorf("not in the caches")
	}
}

func BuildDerivation(drvPath, specificOutput string, flags flags, cancelInstallation chan struct{}) error {
	cmd := exec.Command("nix", "build", drvPath+"^"+specificOutput,
		"--option", "substituters", flags.caches,
		"--option", "trusted-public-keys", flags.publicKeys,
	)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("error starting the installation command: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("error executing installation command: %w", <-done)
		}

		return nil

	case <-cancelInstallation:
		if err := cmd.Process.Kill(); err != nil {
			return fmt.Errorf("error stopping installation command: %w", err)
		}

		return nil

	}
}
