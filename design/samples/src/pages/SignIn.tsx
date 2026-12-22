import { AuthButton, AuthInput, AuthLayout } from "./auth/Layout";

/** Sign in: one white card on the page, the logo above it and the recovery hint below. */
export default function SignIn() {
  return (
    <AuthLayout
      title="Sign in"
      subtitle="to manage web-lon-1"
      below={
        <>
          Locked out? On the server, run{" "}
          <code className="whitespace-nowrap font-mono text-[13px] text-ink">sudo skpanel admin reset-password</code>
        </>
      }
    >
      <form className="space-y-6">
        <AuthInput label="Email" value="priya@seekahost.example" focus />
        <AuthInput label="Password" type="password" value="hunter2hunter" />
        <AuthButton>Continue</AuthButton>
      </form>
    </AuthLayout>
  );
}
