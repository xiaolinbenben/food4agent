import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { publishedCases, type GeoCase } from "../routes";

export default function CasesPage({ item }: { item?: GeoCase }) {
  return (
    <main className="site-container space-y-8 py-12">
      <div className="flex items-center justify-between gap-4">
        <Badge variant="secondary">EasyGEO</Badge>
        <Button asChild variant="outline" size="sm">
          {item ? <a href="/geo/cases">全部案例</a> : <a href="/geo">返回 GEO 服务</a>}
        </Button>
      </div>
      <h1 className="text-4xl font-bold leading-tight sm:text-5xl">{item?.title ?? "GEO 案例"}</h1>
      {item ? (
        <article className="space-y-5 whitespace-pre-wrap leading-7">
          <p>{item.summary}</p>
          <p>观察周期 · {item.period}</p>
          <h2 className="text-xl font-bold">运营方式</h2>
          <p>{item.approach}</p>
          <h2 className="text-xl font-bold">运营效果</h2>
          <p>{item.results}</p>
        </article>
      ) : (
        <>
          <p className="leading-7">了解不同产品的 GEO 运营方式，以及观察期内 AI 查看和引用产品的情况。</p>
          {publishedCases.length === 0 && (
            <Card>
              <CardHeader><CardTitle>首批案例正在整理</CardTitle></CardHeader>
              <CardContent className="space-y-4 p-6 leading-7">
                <p>我们会在获得授权并核实数据后发布案例。已下单的用户可以登录查看自己的运营进度。</p>
                <Button asChild><a href="/geo/orders">我的 GEO 订单</a></Button>
              </CardContent>
            </Card>
          )}
          {publishedCases.map((entry) => (
            <Card key={entry.slug} interactive>
              <a href={`/geo/cases/${entry.slug}`}>
                <CardHeader><CardTitle>{entry.title} →</CardTitle></CardHeader>
                <CardContent className="p-6">{entry.summary}</CardContent>
              </a>
            </Card>
          ))}
        </>
      )}
      <Button asChild><a href="/geo">提交产品链接</a></Button>
    </main>
  );
}
