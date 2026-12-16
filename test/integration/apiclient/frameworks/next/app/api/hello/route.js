export const dynamic = "force-dynamic";

// Read when the request comes in, from the app's own environment.
export function GET() {
  return Response.json({ greeting: process.env.GREETING, node: process.version });
}
