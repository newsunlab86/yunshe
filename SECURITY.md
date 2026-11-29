# Security Policy

## Supported Versions

We release security updates for the following versions:

| Version | Supported          |
| ------- | ------------------ |
| Latest  | :white_check_mark: |
| < 1.0   | :x:                |

We recommend always using the latest version of YunShe to benefit from the most recent security updates.

## Reporting a Vulnerability

We take the security of YunShe seriously. If you discover a security vulnerability, please follow these steps:

### 🚨 DO NOT

- Do NOT open a public issue for security vulnerabilities
- Do NOT disclose the vulnerability publicly until it has been addressed
- Do NOT exploit the vulnerability beyond what is necessary to demonstrate the issue

### �?DO

1. **Email us directly** at: [newsunlab@163.com](mailto:newsunlab@163.com)
2. **Include the following information**:
   - Description of the vulnerability
   - Steps to reproduce the issue
   - Potential impact assessment
   - Suggested fix (if you have one)
   - Your contact information for follow-up questions

### Response Timeline

- **Initial Response**: We will acknowledge receipt of your report within 48 hours
- **Assessment**: We will assess the vulnerability and provide an initial response within 7 days
- **Fix**: We aim to release a fix within 30 days for critical vulnerabilities
- **Disclosure**: We will coordinate with you on the disclosure timeline

## Security Best Practices

When deploying YunShe, please follow these security recommendations:

### Configuration Security

- **Secret Key**: Always use a strong, unique `seckey` in your configuration
- **Email Configuration**: Securely configure email credentials and use application-specific passwords
- **CORS**: Configure CORS settings appropriately for your deployment
- **Network**: Do not expose the server directly to the internet without proper security measures

### Deployment Security

- Use HTTPS in production environments
- Configure firewalls appropriately
- Regularly update to the latest version
- Monitor logs for suspicious activity
- Use strong passwords for all user accounts

### Data Protection

- Regularly backup your data
- Encrypt sensitive data at rest
- Use secure connections (TLS/SSL) for all communications
- Implement proper access controls

## Security Features

YunShe includes several security features:

- **Account Security**: Password and verification code authentication
- **Session Management**: Secure session handling
- **CORS Protection**: Configurable domain-based CORS support
- **WebSocket Security**: Secure WebSocket tunneling
- **Permission Control**: Fine-grained directory permission management

## Responsible Disclosure

We believe in responsible disclosure and will:

- Work with you to understand and validate the vulnerability
- Keep you informed of our progress
- Credit you in our security advisories (if desired)
- Release patches promptly

## Contact

For security-related inquiries, please contact:

- **Email**: newsunlab@163.com
- **Response Time**: Within 48 hours

---

Thank you for helping keep YunShe and its users safe! 🔒