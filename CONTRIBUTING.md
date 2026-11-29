# Contributing to YunShe (云舍)

Thank you for your interest in contributing to YunShe! We welcome contributions from the community and are grateful for any help you can provide.

## Code of Conduct

By participating in this project, you agree to abide by our Code of Conduct. Please be respectful and constructive in all interactions.

## How Can I Contribute?

### Reporting Bugs

Before creating bug reports, please check existing issues to see if the problem has already been reported. When creating a bug report, please include:

- **A clear and descriptive title**
- **Steps to reproduce** the behavior
- **Expected behavior** vs **actual behavior**
- **Screenshots** if applicable
- **Environment information**:
  - OS: Windows/Linux
  - Go version
  - YunShe version
- **Additional context** that might help diagnose the issue

### Suggesting Enhancements

Enhancement suggestions are tracked as GitHub issues. When creating an enhancement suggestion:

- **Use a clear and descriptive title**
- **Provide a detailed description** of the proposed functionality
- **Explain why this enhancement would be useful**
- **List any alternatives** you've considered

### Pull Requests

1. Fork the repository
2. Create a new branch from `main`:
   ```bash
   git checkout -b feature/your-feature-name
   ```
3. Make your changes
4. Test your changes thoroughly
5. Commit your changes with a clear and descriptive message:
   ```bash
   git commit -m "feat: add support for new storage backend"
   ```
6. Push to your fork:
   ```bash
   git push origin feature/your-feature-name
   ```
7. Open a Pull Request against the `main` branch

## Development Setup

### Prerequisites

- Go 1.26 or higher
- Windows or Linux operating system

### Building the Project

```bash
# Clone your fork
git clone https://github.com/YOUR_USERNAME/yunshe.git
cd yunshe

# Build the project
go build -o yunshe .

# Run the project
./yunshe
```

### Code Style

- Follow standard Go conventions and best practices
- Use `gofmt` to format your code
- Write clear, descriptive variable and function names
- Add comments for complex logic

### Commit Message Guidelines

We follow conventional commit messages:

- `feat`: A new feature
- `fix`: A bug fix
- `docs`: Documentation only changes
- `style`: Changes that do not affect the meaning of the code
- `refactor`: A code change that neither fixes a bug nor adds a feature
- `test`: Adding missing tests or correcting existing tests
- `chore`: Changes to the build process or auxiliary tools

## Project Structure

- `yunshe.go` - Main application entry point
- `yunshe.cfg` - Configuration file
- `go.mod` / `go.sum` - Go module dependencies

## Review Process

All submissions, including submissions by project members, require review. We:

- Review all pull requests within 48 hours
- Provide constructive feedback
- May request changes before merging
- Merge pull requests that meet our quality standards

## License

By contributing to YunShe, you agree that your contributions will be licensed under the Apache License 2.0.

## Questions?

If you have any questions about contributing, please:

1. Check existing documentation
2. Search existing issues
3. Open a new issue with your question

Thank you for contributing to YunShe! 🎉