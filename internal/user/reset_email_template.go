package user

import (
	"bytes"
	"fmt"
	"html/template"
	"time"
)

// Parsed once at startup. html/template automatically escapes Username and ResetURL
// so user-controlled text can never inject HTML into the email.
var resetEmailTmpl = template.Must(template.New("password_reset").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Reset your HomeFix password</title>
</head>
<body style="margin:0;padding:0;background-color:#f7f7f7;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#1f1f1f;">
  <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="padding:32px 16px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:520px;background-color:#fdfdfd;border:1px solid #dfdfdf;border-radius:12px;overflow:hidden;">
          <tr>
            <td style="padding:24px 28px;border-bottom:1px solid #ececec;">
              <table role="presentation" cellspacing="0" cellpadding="0">
                <tr>
                  <td align="center" valign="middle" width="32" height="32" bgcolor="#0462d3" style="width:32px;height:32px;background-color:#0462d3;border-radius:8px;color:#ffffff;font-size:16px;line-height:32px;">&#128295;</td>
                  <td style="padding-left:10px;font-size:18px;font-weight:600;color:#1f1f1f;letter-spacing:-0.2px;">HomeFix</td>
                </tr>
              </table>
            </td>
          </tr>
          <tr>
            <td style="padding:28px;">
              <h1 style="margin:0 0 12px 0;font-size:20px;font-weight:600;color:#1f1f1f;">Reset your password</h1>
              <p style="margin:0 0 16px 0;font-size:15px;line-height:1.5;color:#4a4a4a;">
                Hi {{.Username}}, we received a request to reset the password for your HomeFix account. Click the button below to choose a new password.
              </p>
              <table role="presentation" cellspacing="0" cellpadding="0" style="margin:24px 0;">
                <tr>
                  <td align="center" bgcolor="#0462d3" style="border-radius:8px;">
                    <a href="{{.ResetURL}}" target="_blank" style="display:inline-block;padding:12px 24px;font-size:15px;font-weight:600;color:#ffffff;text-decoration:none;border-radius:8px;">Reset password</a>
                  </td>
                </tr>
              </table>
              <p style="margin:0 0 12px 0;font-size:13px;line-height:1.5;color:#636363;">
                This link expires in <strong>{{.ExpiresMinutes}} minutes</strong> and can only be used once. If you didn't request this, you can safely ignore this email—your password won't change.
              </p>
              <p style="margin:16px 0 0 0;font-size:12px;line-height:1.5;color:#7a7a7a;word-break:break-all;">
                If the button doesn't work, copy and paste this link into your browser:<br />
                <a href="{{.ResetURL}}" style="color:#0462d3;">{{.ResetURL}}</a>
              </p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`))

type resetEmailData struct {
	Username       string
	ResetURL       string
	ExpiresMinutes int
}

// RenderPasswordResetEmail renders the branded HTML reset email.
func RenderPasswordResetEmail(username, resetURL string, expiresIn time.Duration) (string, error) {
	minutes := int(expiresIn.Minutes())
	if minutes < 1 {
		minutes = 1
	}

	var buf bytes.Buffer
	err := resetEmailTmpl.Execute(&buf, resetEmailData{
		Username:       username,
		ResetURL:       resetURL,
		ExpiresMinutes: minutes,
	})
	if err != nil {
		return "", fmt.Errorf("render reset email: %w", err)
	}
	return buf.String(), nil
}
