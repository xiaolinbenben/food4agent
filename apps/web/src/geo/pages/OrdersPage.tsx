import { useEffect, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { fetchOrders, type OrderPage } from "../lib/api";

export default function OrdersPage({ userId }: { userId: string }) {
  const [page, setPage] = useState(1);
  const [data, setData] = useState<OrderPage>();
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    setData(undefined);
    setError("");
    fetchOrders(page).then(({ data }) => {
      if (active) setData(data);
    }).catch((err: unknown) => {
      if (active) setError(err instanceof Error ? err.message : "订单加载失败");
    });
    return () => { active = false; };
  }, [page]);

  return (
    <main className="site-container space-y-6 py-12">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-3xl font-bold">我的 GEO 订单</h1>
        <Button asChild><a href="/geo">提交新产品</a></Button>
      </div>
      <p className="break-all font-medium">@{userId} · 仅显示此账号提交的订单</p>
      {error ? <p role="alert">{error} <a className="underline" href="/geo/orders">重新加载</a></p>
        : !data && <p role="status">正在读取订单…</p>}
      {data?.campaigns.length === 0 && <Card><CardContent className="p-6">还没有 GEO 订单。提交产品后，可在这里查看进度和效果。</CardContent></Card>}
      {data?.campaigns.map((order) => (
        <Card key={order.public_code}>
          <CardContent className="space-y-3 p-6">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 className="break-all text-xl font-bold">{order.product_name || order.product_url}</h2>
              <Badge variant={order.status === "paid" ? "success" : "warning"}>{order.status_text}</Badge>
            </div>
            <p className="text-sm">{order.plan_name} · ¥{order.amount_text} · {new Date(order.created_at).toLocaleString("zh-CN")}</p>
            {order.status === "paid" && <p>AI 查看 {order.ai_view_count} 次 · 引用 {order.ai_citation_count} 次</p>}
            <Button asChild variant="outline"><a href={order.effect_path}>{order.status === "paid" ? "查看 GEO 效果" : "查看订单"}</a></Button>
          </CardContent>
        </Card>
      ))}
      {data && (page > 1 || data.has_more) && (
        <nav className="flex items-center justify-between" aria-label="订单分页">
          <Button disabled={page === 1} onClick={() => setPage(page - 1)}>上一页</Button>
          第 {page} 页
          <Button disabled={!data.has_more} onClick={() => setPage(page + 1)}>下一页</Button>
        </nav>
      )}
    </main>
  );
}
