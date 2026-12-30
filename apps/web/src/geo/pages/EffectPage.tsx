import { useEffect, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { fetchCampaign, saveCampaignDetails, saveContact, type Campaign } from "../lib/api";

export default function EffectPage({ code }: { code: string }) {
  const [campaign, setCampaign] = useState<Campaign | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [contactType, setContactType] = useState("email");
  const [contactValue, setContactValue] = useState("");
  const [contactError, setContactError] = useState("");
  const [savingContact, setSavingContact] = useState(false);
  const [productName, setProductName] = useState("");
  const [industry, setIndustry] = useState("");
  const [market, setMarket] = useState("");
  const [supplement, setSupplement] = useState("");
  const [detailsError, setDetailsError] = useState("");
  const [savingDetails, setSavingDetails] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    let timer: number | undefined;
    let attempts = 0;
    const load = () => void fetchCampaign(code)
      .then((result) => {
        if (!cancelled) {
          setCampaign(result.data);
          if (result.data.status === "pending" && attempts++ < 10) {
            timer = window.setTimeout(load, 3000);
          }
          if (result.data.contact_type) {
            setContactType(result.data.contact_type);
          }
          setContactValue(result.data.contact_value);
          setProductName(result.data.product_name);
          setIndustry(result.data.industry);
          setMarket(result.data.market);
          setSupplement(result.data.supplement);
          setDetailsError("");
          setError("");
        }
      })
      .catch((caught: unknown) => {
        if (!cancelled) {
          setCampaign(null);
          setError(caught instanceof Error ? caught.message : "找不到这条 GEO 记录");
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    load();
    return () => {
      window.clearTimeout(timer);
      cancelled = true;
    };
  }, [code]);

  const link = campaign ? `${window.location.origin}/geo/effect/${campaign.public_code}` : "";

  return (
    <main className="min-h-screen bg-background text-foreground">
      <div className="site-container flex min-h-screen flex-col items-center justify-center py-12 text-center">
        <Button asChild variant="outline"><a href="/geo/orders">← 我的 GEO 订单</a></Button>
        <h1 className="mt-6 text-4xl font-bold uppercase leading-none sm:text-6xl">GEO 效果</h1>
        <p className="mt-6 text-base font-medium leading-7">仅下单账号可查看此页。AI 查看和引用次数由运营人员更新。</p>

        {loading && <p className="mt-10 text-sm font-bold uppercase">正在读取…</p>}
        {!loading && error && (
          <Card className="mt-10 w-full">
            <CardContent className="space-y-4 bg-accent p-6">
              <p className="font-bold">{error}</p>
              <Button asChild>
                <a href="/geo">返回 GEO 服务</a>
              </Button>
            </CardContent>
          </Card>
        )}
        {!loading && campaign && (
          <div className="mt-8 w-full space-y-4 text-left">
            <div className="space-y-2">
              <Label htmlFor="effect-link">查看链接</Label>
              <div className="flex flex-col gap-3 sm:flex-row">
                <Input id="effect-link" readOnly value={link} />
                <Button type="button" variant="outline" onClick={() => {
                  if (!navigator.clipboard) {
                    return;
                  }
                  void navigator.clipboard.writeText(link).catch(() => undefined);
                }}>复制</Button>
              </div>
            </div>
            {campaign.status === "paid" && <div className="grid gap-4 sm:grid-cols-2">
              <Metric label="被 AI 查看" value={campaign.ai_view_count} tone="bg-primary" />
              <Metric label="被 AI 引用" value={campaign.ai_citation_count} tone="bg-secondary" />
            </div>}
            {campaign.status === "paid" && (
              <Card>
                <CardHeader>
                  <CardTitle>联系方式</CardTitle>
                </CardHeader>
                <CardContent className="space-y-4 p-6">
                  <p className="text-sm font-medium">付款已完成。留下邮箱或电话，方便我们同步 GEO 效果。</p>
                  <div className="grid gap-4 sm:grid-cols-[10rem_1fr]">
                    <Select value={contactType} onValueChange={setContactType}>
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="email">邮箱</SelectItem>
                        <SelectItem value="phone">电话</SelectItem>
                      </SelectContent>
                    </Select>
                    <Input
                      type={contactType === "phone" ? "tel" : "email"}
                      placeholder={contactType === "phone" ? "手机号" : "name@example.com"}
                      value={contactValue}
                      onChange={(event) => setContactValue(event.target.value)}
                    />
                  </div>
                  {contactError && <p className="text-sm font-bold text-destructive">{contactError}</p>}
                  <Button type="button" disabled={savingContact} onClick={() => {
                    setSavingContact(true);
                    setContactError("");
                    void saveContact(campaign.public_code, contactType, contactValue)
                      .then((result) => setCampaign(result.data))
                      .catch((caught: unknown) => setContactError(caught instanceof Error ? caught.message : "保存失败"))
                      .finally(() => setSavingContact(false));
                  }}>{savingContact ? "保存中…" : "保存联系方式"}</Button>
                  {campaign.contact_text && <p className="text-sm font-bold">已保存：{campaign.contact_text}</p>}
                </CardContent>
              </Card>
            )}
            <Card>
              <CardHeader className="flex-row items-center justify-between gap-3 space-y-0">
                <CardTitle>运营说明</CardTitle>
                <Badge variant={campaign.status === "paid" ? "success" : "warning"}>{campaign.status_text}</Badge>
              </CardHeader>
              <CardContent className="space-y-4 p-6">
                <p className="whitespace-pre-wrap text-sm font-medium leading-7">
                  {campaign.effect_note || (campaign.status === "paid" ? "已付款，正在由人工做 GEO。查看和引用数据会在运营后更新。" : "等待支付宝确认付款。刚完成支付时，页面会自动查询约 30 秒，也可以稍后刷新。")}
                </p>
                <Button type="button" variant="outline" onClick={() => window.location.reload()}>刷新</Button>
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitle>订单详情</CardTitle>
              </CardHeader>
              <CardContent className="space-y-5 p-6">
                <div className="space-y-2">
                  <Label htmlFor="detail-product-url">产品链接</Label>
                  <Input id="detail-product-url" readOnly value={campaign.product_url} placeholder="未提供（产品信息模式）" />
                </div>
                <div className="grid gap-4 sm:grid-cols-2">
                  <div className="space-y-2">
                    <Label htmlFor="detail-product-name">产品名称</Label>
                    <Input id="detail-product-name" maxLength={80} placeholder="AI 会根据链接识别" value={productName} onChange={(event) => setProductName(event.target.value)} />
                  </div>
                  <div className="space-y-2">
                    <Label htmlFor="detail-industry">所属行业</Label>
                    <Input id="detail-industry" maxLength={80} placeholder="AI 会根据链接识别" value={industry} onChange={(event) => setIndustry(event.target.value)} />
                  </div>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="detail-market">市场区域</Label>
                  <Select value={market || "unset"} onValueChange={(value) => setMarket(value === "unset" ? "" : value)}>
                    <SelectTrigger id="detail-market"><SelectValue placeholder="不选择" /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="unset">不选择</SelectItem>
                      <SelectItem value="domestic">国内</SelectItem>
                      <SelectItem value="global">全球</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="detail-supplement">补充信息</Label>
                  <Textarea id="detail-supplement" maxLength={500} rows={4} placeholder="补充卖点、场景或希望 AI 了解的信息" value={supplement} onChange={(event) => setSupplement(event.target.value)} />
                </div>
                {detailsError && <p className="text-sm font-bold text-destructive">{detailsError}</p>}
                <div className="flex flex-wrap items-center gap-4">
                  <Button type="button" disabled={savingDetails} onClick={() => {
                    setSavingDetails(true);
                    setDetailsError("");
                    void saveCampaignDetails(campaign.public_code, { product_name: productName, industry, market, supplement })
                      .then((result) => setCampaign(result.data))
                      .catch((caught: unknown) => setDetailsError(caught instanceof Error ? caught.message : "保存失败"))
                      .finally(() => setSavingDetails(false));
                  }}>{savingDetails ? "保存中…" : "保存订单详情"}</Button>
                  <p className="text-sm text-muted-foreground">套餐 {campaign.plan_name || "—"}</p>
                </div>
              </CardContent>
            </Card>
          </div>
        )}
      </div>
    </main>
  );
}

function Metric({ label, value, tone }: { label: string; value: number; tone: string }) {
  return (
    <Card>
      <CardContent className={`p-6 ${tone}`}>
        <p className="text-sm font-bold uppercase">{label}</p>
        <p className="mt-3 font-mono text-5xl font-bold">{value}</p>
      </CardContent>
    </Card>
  );
}

