# fullsend-infra
Integrating AI agents into the Konflux secure supply chain

![Container Tests](https://github.com/ifireball/fullsend-infra/workflows/Container%20Tests/badge.svg)

## Issue plan agent

A GitHub Actions workflow (`.github/workflows/issue-plan-agent.yml`) maintains a **single bot comment** on issues and can generate an implementation **plan** when a maintainer adds the **`plan`** label and the thread passes authorization checks. Only logins listed in the **`PLAN_AGENT_MAINTAINERS`** repository variable count as maintainers for that policy; if a non-listed user or a bot applied the label, or if the issue or comments changed after the last authorized label event, the agent **removes** **`plan`** and does **not** send thread content to a model until a maintainer reviews and re-adds the label.

- **Security policy:** [docs/plan-agent/security.md](docs/plan-agent/security.md)  
- **Setup (GitHub + Anthropic or Vertex):** [docs/plan-agent/setup.md](docs/plan-agent/setup.md)

## UBI 10 Development Container

This repository includes a UBI 10-based container image that provides a complete development environment with Claude Code and essential build tools.

**Continuous Integration**: Automated tests run on every push and pull request via GitHub Actions, ensuring all tools work correctly.

### Included Tools

The container includes the following tools and versions:

- **Claude Code**: v2.1.83 (AI-powered development assistant)
- **Git**: v2.45 (version control)
- **C/C++ Development**: GCC 14.2, G++ 14.2, Make, and complete Development Tools
- **Python**: v3.12 with pip and development headers
- **Golang**: v1.23/1.24 via go-toolset
- **Node.js**: v18+ with npm
- **jq**: v1.8.1 (JSON processor)
- **yq**: v4.52.4 (YAML processor)

All external tools (jq, yq, Claude Code) are pinned to specific versions for reproducible builds. System packages from UBI repositories use the latest available versions to receive security updates.

### Building the Container

```bash
# Using Podman (recommended)
podman build -t ubi-claude-dev:latest -f Containerfile .

# Or using Docker
docker build -t ubi-claude-dev:latest -f Containerfile .
```

The build process includes automatic verification of all installed tools. The build will fail if any tool is missing or broken.

### Testing

The container includes a comprehensive Go-based test suite that verifies all tools work correctly:

```bash
# Ensure Go is available via mise
mise install

# Run all tests
mise exec -- go test -v ./...

# Run specific test
mise exec -- go test -v -run TestToolsInstalled
```

Tests include:
- Container build verification
- Tool installation checks (git, gcc, g++, python, go, node, jq, yq, claude)
- C/C++ compilation and execution
- Python script execution
- Go compilation and execution
- Node.js script execution
- jq JSON processing
- yq YAML processing

#### Continuous Integration

The repository includes a GitHub Actions workflow (`.github/workflows/container-tests.yml`) that automatically:
- Runs on every push and pull request
- Sets up Go environment
- Executes the full test suite
- Builds the container image
- Verifies all tools are accessible

This ensures the container builds successfully and all tools work correctly in a clean CI environment.

### Usage

#### Interactive Development Shell

```bash
# Start an interactive shell
podman run -it --rm -v $(pwd):/workspace ubi-claude-dev:latest

# Or with current directory mounted
podman run -it --rm -v $(pwd):/workspace -w /workspace ubi-claude-dev:latest
```

#### Using Claude Code

```bash
# Run Claude Code with your API key
podman run -it --rm \
  -v $(pwd):/workspace \
  -e ANTHROPIC_API_KEY="${ANTHROPIC_API_KEY}" \
  ubi-claude-dev:latest \
  claude
```

#### CI/CD Integration

```bash
# Run tests in container
podman run --rm -v $(pwd):/workspace ubi-claude-dev:latest \
  sh -c "cd /workspace && go test ./..."

# Build Go project
podman run --rm -v $(pwd):/workspace ubi-claude-dev:latest \
  sh -c "cd /workspace && go build -o app ."

# Run Python tests
podman run --rm -v $(pwd):/workspace ubi-claude-dev:latest \
  sh -c "cd /workspace && python3 -m pytest"
```

#### As a Base Image

```dockerfile
FROM ubi-claude-dev:latest

# Add project-specific dependencies
RUN pip3 install --no-cache-dir -r requirements.txt

# Add application code
COPY . /app
WORKDIR /app

CMD ["python3", "app.py"]
```

### Security Features

- **Base Image**: Official Red Hat Universal Base Image 10
- **Checksum Verification**: All external binaries (jq, yq) verified with SHA256 checksums
- **HTTPS Downloads**: All downloads use HTTPS with ca-certificates for TLS verification
- **No Secrets**: No secrets or credentials in the image
- **Minimal Attack Surface**: Only required packages installed
- **Reproducible Builds**: External tools pinned to specific versions

### Maintenance

#### Updating Pinned Versions

**jq:**
1. Check latest release: https://github.com/jqlang/jq/releases
2. Calculate checksum: `curl -sL <url> | sha256sum`
3. Update version and checksum in Containerfile

**yq:**
1. Check latest release: https://github.com/mikefarah/yq/releases
2. Calculate checksum: `curl -sL <url> | sha256sum`
3. Update version and checksum in Containerfile

**Claude Code:**
1. Check npm: `npm view @anthropic-ai/claude-code version`
2. Update version in Containerfile npm install command

**System Packages:**
Rebuild with latest UBI packages: `podman build --no-cache -t ubi-claude-dev:latest -f Containerfile .`

### Container Architecture

The Containerfile uses a multi-layer design for optimal caching:

1. **Base**: UBI 10.1 official image
2. **Repository Setup**: Enable CodeReady Builder for development packages
3. **System Packages**: Install all UBI-provided tools in one layer
4. **jq**: Download and verify pinned binary
5. **yq**: Download and verify pinned binary
6. **Claude Code**: Install pinned version via npm
7. **Verification**: Test all tools and print versions

This design allows updating external tools independently without rebuilding everything, while system packages are grouped for efficient caching.

### Size Optimization

- Combined RUN commands to reduce layers
- Aggressive cache cleanup (`dnf clean all`, `npm cache clean --force`)
- Temporary files removed in same layer
- .containerignore excludes unnecessary build context
- Estimated final size: ~1.1GB
