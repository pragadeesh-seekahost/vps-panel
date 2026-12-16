"use client";
import { useState } from "react";

// NEXT_PUBLIC_ values are built into the page; the button needs the page's JavaScript from /_next/static/.
export default function Page() {
  const [n, setN] = useState(0);
  return (
    <main>
      <p>{`ci-next built=${process.env.NEXT_PUBLIC_BUILT_WITH}`}</p>
      <button onClick={() => setN(n + 1)}>{`clicked ${n}`}</button>
    </main>
  );
}
