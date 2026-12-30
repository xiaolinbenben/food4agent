import { useEffect } from "react";
import { siteOrigin } from "@/catalog";
import { SiteHeader } from "@/components/brand-logo";
import { Button } from "@/components/ui/button";
import { useSession } from "@/console/session";
import { loginHref } from "./lib/api";
import { parseGeoRoute } from "./routes";
import EffectPage from "./pages/EffectPage";
import HomePage from "./pages/HomePage";
import CasesPage from "./pages/CasesPage";
import OrdersPage from "./pages/OrdersPage";

export default function GeoApp() {
  const route = parseGeoRoute(window.location.pathname);
  const session = useSession();
  const privatePage = route.kind === "orders" || route.kind === "effect";

  useEffect(() => {
    document.title = `${route.title} · Food4Agent`;
  }, [route.title]);

  useEffect(() => {
    if (privatePage && session.status === "guest") window.location.replace(loginHref());
  }, [privatePage, session.status]);

  return (
    <>
      {privatePage || route.kind === "missing"
        ? <meta name="robots" content="noindex,nofollow" />
        : <link rel="canonical" href={siteOrigin + window.location.pathname.replace(/\/$/, "")} />}
      <SiteHeader />
      {route.kind === "home" && <HomePage />}
      {route.kind === "cases" && <CasesPage />}
      {route.kind === "case" && <CasesPage item={route.item} />}
      {privatePage && !session.account && <main className="site-container py-8" role="status">正在确认登录状态…</main>}
      {route.kind === "orders" && session.account && <OrdersPage userId={session.account.user_id} />}
      {route.kind === "effect" && session.account && <EffectPage code={route.code} />}
      {route.kind === "missing" && (
        <main className="site-container space-y-6 py-12">
          <h1 className="text-3xl font-bold">{route.title}</h1>
          <Button asChild><a href="/geo">返回 GEO 服务</a></Button>
        </main>
      )}
    </>
  );
}
