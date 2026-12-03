import { OTPCodeStep, PasswordStrength } from "@/components/common";
import { useDocumentTitle, usePublicSettings, useResetPasswordWithOTPMutation } from "@/hooks";
import { BookOpen, KeyRound, Loader2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router-dom";

export function ForgotPasswordPage() {
  const navigate = useNavigate();
  const { t } = useTranslation();
  useDocumentTitle(t("auth.reset_title", "Reset Password"));
  const settings = usePublicSettings();
  const resetMutation = useResetPasswordWithOTPMutation();

  const [email, setEmail] = useState("");
  const [ticket, setTicket] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [validationError, setValidationError] = useState("");

  const handleSubmit = (e: React.SyntheticEvent) => {
    e.preventDefault();
    setValidationError("");
    if (password.length < 8) {
      setValidationError(t("auth.password_min", "Minimum 8 characters"));
      return;
    }
    if (password !== confirmPassword) {
      setValidationError(
        t("auth.passwords_do_not_match", "New passwords do not match"),
      );
      return;
    }
    resetMutation.mutate(
      { email, otp_ticket: ticket, new_password: password },
      { onSuccess: () => navigate("/login", { replace: true }) },
    );
  };

  if (settings && !settings.password_reset_enabled) {
    return (
      <main
        id="main-content"
        className="min-h-screen bg-base-200 flex items-center justify-center p-4"
      >
        <div className="card w-full max-w-md bg-base-100 shadow-xl text-center">
          <div className="card-body items-center gap-4">
            <BookOpen size={40} className="text-base-content/30" aria-hidden="true" />
            <h1 className="text-xl font-bold">
              {t("auth.reset_disabled", "Password Reset Disabled")}
            </h1>
            <p className="text-sm text-base-content/60">
              {t(
                "auth.reset_disabled_desc",
                "Password reset by email is currently disabled. Ask an administrator to reset your password.",
              )}
            </p>
            <Link to="/login" className="btn btn-primary btn-sm">
              {t("auth.login", "Sign in")}
            </Link>
          </div>
        </div>
      </main>
    );
  }

  return (
    <main
      id="main-content"
      className="min-h-screen bg-base-200 flex items-center justify-center p-4"
    >
      <div className="card w-full max-w-md bg-base-100 shadow-xl">
        <div className="card-body">
          <div className="flex flex-col items-center gap-2 mb-4">
            <div className="w-14 h-14 rounded-2xl bg-primary/10 flex items-center justify-center">
              <KeyRound size={28} className="text-primary" aria-hidden="true" />
            </div>
            <h1 className="text-2xl font-bold">
              {t("auth.reset_title", "Reset Password")}
            </h1>
            <p className="text-sm text-base-content/60">
              {t(
                "auth.reset_desc",
                "We'll email you a code to confirm it's your account.",
              )}
            </p>
          </div>

          <form onSubmit={handleSubmit} className="flex flex-col gap-3">
            <div className="form-control">
              <label htmlFor="forgot-email" className="label">
                <span className="label-text font-semibold">
                  {t("auth.email", "Email")}
                </span>
              </label>
              <input
                id="forgot-email"
                type="email"
                placeholder="account@example.com"
                className="input input-bordered w-full"
                value={email}
                onChange={(e) => {
                  setEmail(e.target.value);
                  setTicket("");
                }}
                required
                autoComplete="email"
              />
            </div>

            {!ticket ? (
              <OTPCodeStep
                email={email}
                purpose="password_reset"
                onVerified={setTicket}
              />
            ) : (
              <>
                <div className="alert alert-success py-2 text-sm rounded-lg">
                  {t("auth.otp_verified", "Email verified")}
                </div>
                <div className="form-control">
                  <label htmlFor="forgot-new-password" className="label">
                    <span className="label-text font-semibold">
                      {t("auth.new_password", "New password")}
                    </span>
                  </label>
                  <input
                    id="forgot-new-password"
                    type="password"
                    placeholder={t("auth.password_min", "Minimum 8 characters")}
                    className="input input-bordered w-full"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    required
                    minLength={8}
                    autoComplete="new-password"
                  />
                  {password.length > 0 && (
                    <PasswordStrength password={password} />
                  )}
                </div>

                <div className="form-control">
                  <label htmlFor="forgot-confirm-password" className="label">
                    <span className="label-text font-semibold">
                      {t("settings.confirm_password", "Confirm new password")}
                    </span>
                  </label>
                  <input
                    id="forgot-confirm-password"
                    type="password"
                    placeholder={t("auth.password_min", "Minimum 8 characters")}
                    className="input input-bordered w-full"
                    value={confirmPassword}
                    onChange={(e) => {
                      setConfirmPassword(e.target.value);
                      setValidationError("");
                    }}
                    required
                    minLength={8}
                    autoComplete="new-password"
                  />
                </div>

                {(validationError || resetMutation.error) && (
                  <div className="alert alert-error py-2 text-sm rounded-lg">
                    {validationError ||
                      (resetMutation.error instanceof Error
                        ? resetMutation.error.message
                        : String(resetMutation.error))}
                  </div>
                )}

                <button
                  className="btn btn-primary mt-2"
                  disabled={resetMutation.isPending}
                >
                  {resetMutation.isPending ? (
                    <Loader2 className="animate-spin" size={20} />
                  ) : null}
                  {t("auth.reset_submit", "Set new password")}
                </button>
              </>
            )}
          </form>

          <div className="text-center mt-2">
            <Link to="/login" className="text-sm link link-hover">
              {t("auth.back_to_login", "Back to sign in")}
            </Link>
          </div>
        </div>
      </div>
    </main>
  );
}
