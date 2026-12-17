import { NextResponse, type NextRequest } from "next/server";

// Optimistic check only: if there is no session cookie at all, skip rendering the
// dashboard and go straight to sign-in. Whether the cookie is *valid* is decided by the
// Go API on every request; this never grants access by itself.
export function proxy(request: NextRequest) {
  if (!request.cookies.has("aether_session")) {
    const url = new URL("/login", request.url);
    url.searchParams.set("next", request.nextUrl.pathname + request.nextUrl.search);
    return NextResponse.redirect(url);
  }
  return NextResponse.next();
}

export const config = {
  matcher: ["/dashboard", "/projects/:path*"],
};
