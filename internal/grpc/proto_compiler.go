package grpc

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ProtoCompiler handles proto file compilation
type ProtoCompiler struct {
	protoDir    string
	outputDir   string
	protocPath  string
}

// NewProtoCompiler creates a new proto compiler
func NewProtoCompiler(protoDir, outputDir string) *ProtoCompiler {
	// Find protoc in PATH
	protocPath, err := exec.LookPath("protoc")
	if err != nil {
		log.Printf("⚠️  protoc not found in PATH, proto compilation may fail")
		protocPath = "protoc"
	}

	return &ProtoCompiler{
		protoDir:   protoDir,
		outputDir:  outputDir,
		protocPath: protocPath,
	}
}

// CompileProto compiles a proto file to Go code
func (c *ProtoCompiler) CompileProto(protoFilePath string) error {
	// Ensure output directory exists
	if err := os.MkdirAll(c.outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Extract service name from filename
	filename := filepath.Base(protoFilePath)
	serviceName := strings.TrimSuffix(filename, ".proto")

	log.Printf("📝 Compiling proto: %s", serviceName)

	// Run protoc
	// protoc --go_out=. --go-grpc_out=. --proto_path=. yourfile.proto
	cmd := exec.Command(
		c.protocPath,
		fmt.Sprintf("--go_out=%s", c.outputDir),
		fmt.Sprintf("--go-grpc_out=%s", c.outputDir),
		fmt.Sprintf("--proto_path=%s", c.protoDir),
		protoFilePath,
	)

	// Add $HOME/go/bin to PATH for protoc-gen-go and protoc-gen-go-grpc
	homeDir, err := os.UserHomeDir()
	if err != nil {
		log.Printf("⚠️  Failed to get home directory: %v", err)
	} else {
		goBinPath := filepath.Join(homeDir, "go", "bin")
		currentPath := os.Getenv("PATH")
		cmd.Env = append(os.Environ(), fmt.Sprintf("PATH=%s:%s", goBinPath, currentPath))
	}

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("protoc compilation failed: %w", err)
	}

	log.Printf("✓ Proto compiled: %s", serviceName)
	return nil
}

// CompileAll compiles all proto files in the proto directory
func (c *ProtoCompiler) CompileAll() error {
	files, err := filepath.Glob(filepath.Join(c.protoDir, "*.proto"))
	if err != nil {
		return fmt.Errorf("failed to list proto files: %w", err)
	}

	if len(files) == 0 {
		log.Println("No proto files to compile")
		return nil
	}

	for _, file := range files {
		if err := c.CompileProto(file); err != nil {
			log.Printf("⚠️  Failed to compile %s: %v", filepath.Base(file), err)
			// Continue with other files
		}
	}

	return nil
}
