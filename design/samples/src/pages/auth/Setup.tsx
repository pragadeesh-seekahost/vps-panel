import { Check, Copy, Download } from "lucide-react";
import { AuthButton, AuthInput, AuthLayout, AuthLink, AuthNote } from "./Layout";

/** A stand-in QR code: a fixed pattern with the three corner squares. Always dark on white, as phones scan best. */
function QrCode() {
  const n = 25;
  const cells: [number, number][] = [];
  for (let y = 0; y < n; y++)
    for (let x = 0; x < n; x++) {
      const corner = (x < 8 && y < 8) || (x > n - 9 && y < 8) || (x < 8 && y > n - 9);
      if (!corner && (x * 7 + y * 13 + x * y) % 5 < 2) cells.push([x, y]);
    }
  const finder = (x: number, y: number) => (
    <g key={`${x}-${y}`}>
      <rect x={x} y={y} width={7} height={7} rx={1.5} fill="#111827" />
      <rect x={x + 1} y={y + 1} width={5} height={5} rx={1} fill="#ffffff" />
      <rect x={x + 2} y={y + 2} width={3} height={3} rx={0.5} fill="#111827" />
    </g>
  );
  return (
    <svg
      viewBox={`-2 -2 ${n + 4} ${n + 4}`}
      className="h-44 w-44 rounded-xl bg-white ring-1 ring-inset ring-line"
      role="img"
      aria-label="QR code for your authenticator app"
    >
      {cells.map(([x, y]) => (
        <rect key={`${x}.${y}`} x={x} y={y} width={1} height={1} fill="#111827" />
      ))}
      {finder(0, 0)}
      {finder(n - 7, 0)}
      {finder(0, n - 7)}
    </svg>
  );
}

const codes = [
  "k7m2-q9xw-4p3d",
  "h8tz-2nvb-6rqe",
  "w3ce-p5ky-9mja",
  "u6fd-r8sq-2hxn",
  "b4ng-t7wz-5vkc",
  "e9pr-3jhm-8tdu",
  "m2xs-6qfa-4wzb",
  "c5kv-9dep-7nrt",
  "z8hw-4ubn-3cqs",
  "r6ta-2mkx-9fpe",
];

export function ClaimStep() {
  return (
    <AuthLayout step={1} title="Claim this server">
      <form className="space-y-5">
        <AuthNote>
          The claim code is shown when you log in to the server over SSH. You can also run{" "}
          <code className="font-mono text-[13px] text-ink">sudo skpanel claim-token</code>.
        </AuthNote>
        <AuthInput label="Claim code" placeholder="xxxx-xxxx-xxxx-xxxx" focus />
        <AuthButton>Continue</AuthButton>
        <AuthLink>Use the root password instead</AuthLink>
      </form>
    </AuthLayout>
  );
}

export function AccountStep() {
  return (
    <AuthLayout step={2} title="Create your admin account" subtitle="You'll use this to sign in to the panel.">
      <form className="space-y-5">
        <AuthInput label="Email" value="priya@seekahost.example" />
        <AuthInput
          label="Password"
          type="password"
          value="a short sentence"
          hint="At least 12 characters. A short sentence is easy to remember and hard to guess."
          focus
        />
        <AuthInput label="Confirm password" type="password" />
        <AuthButton>Continue</AuthButton>
      </form>
    </AuthLayout>
  );
}

export function TwoStepContent({ submit }: { submit: string }) {
  return (
    <div className="space-y-6">
      <ol className="list-decimal space-y-1.5 pl-5 text-sm text-ink-muted">
        <li>
          Open an authenticator app on your phone (Google Authenticator, Microsoft Authenticator, 1Password, Authy…).
        </li>
        <li>Scan this QR code.</li>
        <li>Enter the 6-digit code the app shows.</li>
      </ol>
      <div className="flex flex-col items-center gap-3">
        <QrCode />
        <AuthLink>Can't scan? Enter a key instead</AuthLink>
      </div>
      <AuthInput label="6-digit code" placeholder="000 000" focus />
      <AuthButton>{submit}</AuthButton>
    </div>
  );
}

export function TwoStepStep() {
  return (
    <AuthLayout
      step={3}
      title="Set up two-step login"
      subtitle="Every sign-in will need a code from your phone as well as your password."
    >
      <TwoStepContent submit="Create account" />
    </AuthLayout>
  );
}

export function CodesStep() {
  return (
    <AuthLayout
      step={4}
      title="Save your recovery codes"
      subtitle="If you lose your phone, each of these codes lets you sign in once. Store them somewhere safe, like a password manager."
    >
      <div className="space-y-5">
        <div className="rounded-xl border-card border-edge p-4">
          <ul className="grid grid-cols-2 gap-x-6 gap-y-2 font-mono text-sm">
            {codes.map((c) => (
              <li key={c}>{c}</li>
            ))}
          </ul>
          <div className="mt-4 flex gap-2 border-t border-line pt-4">
            <button className="inline-flex items-center gap-1.5 rounded-full border-card border-edge px-3 py-1.5 text-xs">
              <Copy size={14} />
              Copy
            </button>
            <button className="inline-flex items-center gap-1.5 rounded-full border-card border-edge px-3 py-1.5 text-xs">
              <Download size={14} />
              Download
            </button>
          </div>
        </div>
        <label className="flex items-center gap-2.5 text-sm">
          <span className="flex h-5 w-5 items-center justify-center rounded-md bg-brand text-white">
            <Check size={14} />
          </span>
          I've saved my recovery codes.
        </label>
        <AuthButton>Go to the panel</AuthButton>
      </div>
    </AuthLayout>
  );
}

/** First sign-in of a user added by someone else: they replace the temporary password. */
export function Welcome() {
  return (
    <AuthLayout title="Welcome" subtitle="Choose your own password">
      <form className="space-y-5">
        <AuthInput label="Temporary password" type="password" value="temporary-pass" />
        <AuthInput
          label="New password"
          type="password"
          value="three random words"
          hint="At least 12 characters. A few random words work well."
          focus
        />
        <AuthInput label="New password again" type="password" />
        <AuthButton>Continue</AuthButton>
      </form>
    </AuthLayout>
  );
}

/** After an admin resets someone's two-step login from the server. */
export function Enrol() {
  return (
    <AuthLayout
      title="Turn on two-step login"
      subtitle="Two-step login was reset from the server. Add your account to an authenticator app to continue."
    >
      <TwoStepContent submit="Turn on two-step login" />
    </AuthLayout>
  );
}
