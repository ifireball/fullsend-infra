package container_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	imageName    = "ubi-claude-dev:test"
	containerDir = "."
)

// readOutput reads all content from an io.Reader and returns it as a string
func readOutput(r io.Reader) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// TestContainerBuild verifies the container builds successfully
func TestContainerBuild(t *testing.T) {
	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		FromDockerfile: testcontainers.FromDockerfile{
			Context:    containerDir,
			Dockerfile: "Containerfile",
			BuildArgs:  map[string]*string{},
			PrintBuildLog: true,
		},
		WaitingFor: wait.ForLog("=== Verification Complete ===").WithStartupTimeout(10 * time.Minute),
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          false,
	})
	if err != nil {
		t.Fatalf("Failed to build container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	t.Log("Container built successfully")
}

// TestToolsInstalled verifies all required tools are installed and accessible
func TestToolsInstalled(t *testing.T) {
	ctx := context.Background()

	// Build and start the container
	req := testcontainers.ContainerRequest{
		FromDockerfile: testcontainers.FromDockerfile{
			Context:    containerDir,
			Dockerfile: "Containerfile",
			PrintBuildLog: false,
		},
		Cmd: []string{"sleep", "infinity"},
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Fatalf("Failed to start container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	tests := []struct {
		name    string
		command []string
		wantIn  string
	}{
		{"Git", []string{"git", "--version"}, "git version"},
		{"GCC", []string{"gcc", "--version"}, "gcc"},
		{"G++", []string{"g++", "--version"}, "g++"},
		{"Make", []string{"make", "--version"}, "GNU Make"},
		{"Python", []string{"python3", "--version"}, "Python 3."},
		{"Pip", []string{"pip3", "--version"}, "pip"},
		{"Go", []string{"go", "version"}, "go version"},
		{"Node.js", []string{"node", "--version"}, "v"},
		{"npm", []string{"npm", "--version"}, "."},
		{"jq", []string{"jq", "--version"}, "jq-"},
		{"yq", []string{"yq", "--version"}, "yq"},
		{"Claude Code", []string{"claude", "--version"}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exitCode, output, err := container.Exec(ctx, tt.command)
			if err != nil {
				t.Fatalf("Failed to execute command: %v", err)
			}

			outputStr, err := readOutput(output)
			if err != nil {
				t.Fatalf("Failed to read output: %v", err)
			}

			if exitCode != 0 {
				t.Fatalf("Command exited with code %d: %s", exitCode, outputStr)
			}

			if tt.wantIn != "" && !strings.Contains(outputStr, tt.wantIn) {
				t.Errorf("Expected output to contain %q, got: %s", tt.wantIn, outputStr)
			}
			t.Logf("%s version output: %s", tt.name, strings.TrimSpace(outputStr))
		})
	}
}

// TestCCompilation verifies C compilation works
func TestCCompilation(t *testing.T) {
	ctx := context.Background()

	container, err := setupContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	// Create a simple C program
	createCmd := []string{"sh", "-c", `echo 'int main(){return 0;}' > /tmp/test.c`}
	exitCode, output, err := container.Exec(ctx, createCmd)
	if err != nil || exitCode != 0 {
		t.Fatalf("Failed to create test file: %v, output: %s", err, output)
	}

	// Compile the program
	compileCmd := []string{"gcc", "/tmp/test.c", "-o", "/tmp/test"}
	exitCode, output, err = container.Exec(ctx, compileCmd)
	if err != nil {
		t.Fatalf("Failed to execute gcc: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("gcc failed with exit code %d: %s", exitCode, output)
	}

	// Run the compiled program
	runCmd := []string{"/tmp/test"}
	exitCode, output, err = container.Exec(ctx, runCmd)
	if err != nil {
		t.Fatalf("Failed to execute compiled program: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("Compiled program exited with code %d: %s", exitCode, output)
	}

	t.Log("C compilation and execution successful")
}

// TestCppCompilation verifies C++ compilation works
func TestCppCompilation(t *testing.T) {
	ctx := context.Background()

	container, err := setupContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	// Create a simple C++ program
	createCmd := []string{"sh", "-c", `echo 'int main(){return 0;}' > /tmp/test.cpp`}
	exitCode, output, err := container.Exec(ctx, createCmd)
	if err != nil || exitCode != 0 {
		t.Fatalf("Failed to create test file: %v, output: %s", err, output)
	}

	// Compile the program
	compileCmd := []string{"g++", "/tmp/test.cpp", "-o", "/tmp/testcpp"}
	exitCode, output, err = container.Exec(ctx, compileCmd)
	if err != nil {
		t.Fatalf("Failed to execute g++: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("g++ failed with exit code %d: %s", exitCode, output)
	}

	// Run the compiled program
	runCmd := []string{"/tmp/testcpp"}
	exitCode, output, err = container.Exec(ctx, runCmd)
	if err != nil {
		t.Fatalf("Failed to execute compiled program: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("Compiled program exited with code %d: %s", exitCode, output)
	}

	t.Log("C++ compilation and execution successful")
}

// TestGoCompilation verifies Go compilation and execution works
func TestGoCompilation(t *testing.T) {
	ctx := context.Background()

	container, err := setupContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	// Create a simple Go program
	createCmd := []string{"sh", "-c", `echo 'package main; func main(){}' > /tmp/main.go`}
	exitCode, output, err := container.Exec(ctx, createCmd)
	if err != nil || exitCode != 0 {
		t.Fatalf("Failed to create test file: %v, output: %s", err, output)
	}

	// Run the Go program
	runCmd := []string{"sh", "-c", "cd /tmp && go run main.go"}
	exitCode, output, err = container.Exec(ctx, runCmd)
	if err != nil {
		t.Fatalf("Failed to execute go run: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("go run failed with exit code %d: %s", exitCode, output)
	}

	t.Log("Go compilation and execution successful")
}

// TestPythonExecution verifies Python script execution works
func TestPythonExecution(t *testing.T) {
	ctx := context.Background()

	container, err := setupContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	// Run a simple Python script
	cmd := []string{"python3", "-c", "print('Python works')"}
	exitCode, output, err := container.Exec(ctx, cmd)
	if err != nil {
		t.Fatalf("Failed to execute python3: %v", err)
	}

	outputStr, err := readOutput(output)
	if err != nil {
		t.Fatalf("Failed to read output: %v", err)
	}

	if exitCode != 0 {
		t.Fatalf("python3 failed with exit code %d: %s", exitCode, outputStr)
	}

	if !strings.Contains(outputStr, "Python works") {
		t.Fatalf("Expected 'Python works' in output, got: %s", outputStr)
	}

	t.Log("Python execution successful")
}

// TestNodeExecution verifies Node.js script execution works
func TestNodeExecution(t *testing.T) {
	ctx := context.Background()

	container, err := setupContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	// Run a simple Node.js script
	cmd := []string{"node", "-e", "console.log('Node.js works')"}
	exitCode, output, err := container.Exec(ctx, cmd)
	if err != nil {
		t.Fatalf("Failed to execute node: %v", err)
	}

	outputStr, err := readOutput(output)
	if err != nil {
		t.Fatalf("Failed to read output: %v", err)
	}

	if exitCode != 0 {
		t.Fatalf("node failed with exit code %d: %s", exitCode, outputStr)
	}

	if !strings.Contains(outputStr, "Node.js works") {
		t.Fatalf("Expected 'Node.js works' in output, got: %s", outputStr)
	}

	t.Log("Node.js execution successful")
}

// TestJqProcessing verifies jq JSON processing works
func TestJqProcessing(t *testing.T) {
	ctx := context.Background()

	container, err := setupContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	// Test jq JSON processing
	cmd := []string{"sh", "-c", `echo '{"test":"value"}' | jq .test`}
	exitCode, output, err := container.Exec(ctx, cmd)
	if err != nil {
		t.Fatalf("Failed to execute jq: %v", err)
	}

	outputStr, err := readOutput(output)
	if err != nil {
		t.Fatalf("Failed to read output: %v", err)
	}

	if exitCode != 0 {
		t.Fatalf("jq failed with exit code %d: %s", exitCode, outputStr)
	}

	outputStr = strings.TrimSpace(outputStr)
	if !strings.Contains(outputStr, "value") {
		t.Fatalf("Expected 'value' in jq output, got: %s", outputStr)
	}

	t.Log("jq JSON processing successful")
}

// TestYqProcessing verifies yq YAML processing works
func TestYqProcessing(t *testing.T) {
	ctx := context.Background()

	container, err := setupContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("Failed to terminate container: %v", err)
		}
	}()

	// Test yq YAML processing
	cmd := []string{"sh", "-c", `echo 'test: value' | yq '.test'`}
	exitCode, output, err := container.Exec(ctx, cmd)
	if err != nil {
		t.Fatalf("Failed to execute yq: %v", err)
	}

	outputStr, err := readOutput(output)
	if err != nil {
		t.Fatalf("Failed to read output: %v", err)
	}

	if exitCode != 0 {
		t.Fatalf("yq failed with exit code %d: %s", exitCode, outputStr)
	}

	outputStr = strings.TrimSpace(outputStr)
	if !strings.Contains(outputStr, "value") {
		t.Fatalf("Expected 'value' in yq output, got: %s", outputStr)
	}

	t.Log("yq YAML processing successful")
}

// setupContainer is a helper function to create and start a container for testing
func setupContainer(ctx context.Context) (testcontainers.Container, error) {
	req := testcontainers.ContainerRequest{
		FromDockerfile: testcontainers.FromDockerfile{
			Context:    containerDir,
			Dockerfile: "Containerfile",
			PrintBuildLog: false,
		},
		Cmd: []string{"sleep", "infinity"},
	}

	return testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
}
