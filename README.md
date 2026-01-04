# Version Control Switcher (vcssw)

A CLI tool to manage multiple Git/Azure DevOps identities and contexts.

## Overview

`vcssw` allows developers to seamlessly switch between different "profiles" (Work, Personal, Customer A, Customer B). Each profile encapsulates:

- **Git User Identity** (name, email, signing key)
- **Azure DevOps Tenant & Organizations** (optional)
- **Custom Git Configuration** (SSH keys, credential helpers, etc.)

## Quick Start

### Initialize
```bash
vcssw init
```

### Import from existing .gitconfig
```bash
vcssw import
```

### List profiles
```bash
vcssw list
```

### Switch to a profile
```bash
eval $(vcssw use work)
```

## Development

### Build
```bash
make build
```

### Test
```bash
make test
```

### Install to tools path

```bash
# e.g. on Mac
cp bin/vcssw ~/.local/bin/vcssw
```
