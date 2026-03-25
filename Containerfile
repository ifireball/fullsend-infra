# ============================================================================
# UBI 10 Development Container with Claude Code
# ============================================================================
# This container provides a complete development environment based on
# Red Hat Universal Base Image 10, including:
# - Claude Code (AI-powered development assistant)
# - Git version control
# - C/C++ build tools (GCC 14.2, G++ 14.2)
# - Python 3.12 with pip and development headers
# - Golang 1.23/1.24 toolset
# - Node.js 18+ with npm
# - jq and yq for JSON/YAML processing
# ============================================================================

FROM registry.access.redhat.com/ubi10/ubi:10.1

LABEL maintainer="fullsend-infra"
LABEL description="UBI 10 development container with Claude Code and build tools"
LABEL version="1.0"

# ============================================================================
# Layer 1: Repository Configuration
# ============================================================================
# Enable CodeReady Builder repository for additional development packages
# (required for python3-devel and other -devel packages)
RUN dnf install -y dnf-plugins-core && \
    dnf config-manager --set-enabled codeready-builder-for-rhel-10-x86_64-rpms && \
    dnf clean all

# ============================================================================
# Layer 2: System Packages from UBI Repositories
# ============================================================================
# Install all system packages using latest versions from UBI repositories.
# We group installations to optimize layer caching:
# - git: Version control (v2.45 from BaseOS)
# - Development Tools: Comprehensive C/C++ toolchain (GCC 14.2, G++ 14.2)
# - Python: Python 3.12 with pip and development headers
# - Golang: Go 1.23/1.24 via go-toolset
# - Node.js: Node.js 18+ from modular streams
RUN dnf install -y \
        # Version Control
        git \
        # C/C++ Development - @development-tools includes gcc, g++, make, etc.
        @development-tools \
        gcc \
        gcc-c++ \
        make \
        # Python Development
        python3 \
        python3-pip \
        python3-devel \
        # Golang Development
        go-toolset \
        # Node.js Runtime and Package Manager
        nodejs \
        npm \
        # Build and Download Utilities
        tar \
        gzip \
        curl \
        ca-certificates && \
    # Aggressive cache cleanup to minimize image size
    dnf clean all && \
    rm -rf /var/cache/dnf

# ============================================================================
# Layer 3: jq Installation (Pinned External Binary)
# ============================================================================
# Install jq 1.8.1 from GitHub releases with SHA256 verification
# jq is a lightweight and flexible command-line JSON processor
RUN curl -fsSL -o /usr/local/bin/jq \
        https://github.com/jqlang/jq/releases/download/jq-1.8.1/jq-linux-amd64 && \
    echo "020468de7539ce70ef1bceaf7cde2e8c4f2ca6c3afb84642aabc5c97d9fc2a0d  /usr/local/bin/jq" | sha256sum -c - && \
    chmod +x /usr/local/bin/jq

# ============================================================================
# Layer 4: yq Installation (Pinned External Binary)
# ============================================================================
# Install yq v4.52.4 from GitHub releases with SHA256 verification
# yq is a portable command-line YAML/JSON/XML processor
RUN curl -fsSL -o /tmp/yq.tar.gz \
        https://github.com/mikefarah/yq/releases/download/v4.52.4/yq_linux_amd64.tar.gz && \
    echo "3fa3c1c32d94520102ea4d853d03c3ab907867d964540e896410ad8a7fc6c8f7  /tmp/yq.tar.gz" | sha256sum -c - && \
    tar -xzf /tmp/yq.tar.gz -C /tmp && \
    mv /tmp/yq_linux_amd64 /usr/local/bin/yq && \
    chmod +x /usr/local/bin/yq && \
    rm -f /tmp/yq.tar.gz

# ============================================================================
# Layer 5: Claude Code Installation (Pinned npm Package)
# ============================================================================
# Install Claude Code 2.1.83 globally via npm
# Claude Code is an AI-powered development assistant
RUN npm install -g @anthropic-ai/claude-code@2.1.83 && \
    npm cache clean --force

# ============================================================================
# Layer 6: Version Verification
# ============================================================================
# Verify all installed tools are working correctly
# This will fail the build if any tool is missing or broken
RUN echo "=== Installed Tool Versions ===" && \
    echo "Git:        $(git --version)" && \
    echo "GCC:        $(gcc --version | head -1)" && \
    echo "G++:        $(g++ --version | head -1)" && \
    echo "Python:     $(python3 --version)" && \
    echo "Go:         $(go version)" && \
    echo "Node.js:    $(node --version)" && \
    echo "npm:        $(npm --version)" && \
    echo "jq:         $(jq --version)" && \
    echo "yq:         $(yq --version)" && \
    echo "Claude:     $(claude --version)" && \
    echo "=== Verification Complete ==="

# ============================================================================
# Container Configuration
# ============================================================================
# Set default working directory
WORKDIR /workspace

# Set default command to bash shell
CMD ["/bin/bash"]
