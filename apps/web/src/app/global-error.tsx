"use client";

// Last-resort boundary for errors in the root layout itself.
export default function GlobalError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return (
    <html lang="en" className="dark">
      <body style={{ background: "#16181c", color: "#e8eaed", fontFamily: "system-ui", display: "grid", placeItems: "center", minHeight: "100vh" }}>
        <div style={{ textAlign: "center" }}>
          <h1>Aether hit an unexpected error</h1>
          <p style={{ opacity: 0.7 }}>{error.digest ? `Reference ${error.digest}` : error.message}</p>
          <button onClick={reset} style={{ marginTop: 16, padding: "8px 14px" }}>
            Reload
          </button>
        </div>
      </body>
    </html>
  );
}
