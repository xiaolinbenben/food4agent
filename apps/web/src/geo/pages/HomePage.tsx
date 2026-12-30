import { useEffect, useState, type FormEvent } from "react";
import { ArrowRight, Check } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";
import { useSession } from "@/console/session";
import { createCampaign, fetchPlans, loginHref, type Plan } from "../lib/api";

const maxProductURLLength = 2048;

export default function HomePage() {
  const session = useSession();
  const [inputMode, setInputMode] = useState<"link" | "info">("link");
  const [productURL, setProductURL] = useState("");
  const [productName, setProductName] = useState("");
  const [industry, setIndustry] = useState("");
  const [market, setMarket] = useState("");
  const [supplement, setSupplement] = useState("");
  const [opened, setOpened] = useState(false);
  const [plans, setPlans] = useState<Plan[]>([]);
  const [plansError, setPlansError] = useState("");
  const [planCode, setPlanCode] = useState("");
  const [formError, setFormError] = useState("");
  const [payError, setPayError] = useState("");
  const [paying, setPaying] = useState(false);

  useEffect(() => {
    void fetchPlans()
      .then((result) => {
        setPlans(result.data.plans);
        setPlansError("");
      })
      .catch((error: unknown) => {
        setPlansError(error instanceof Error ? error.message : "套餐暂时加载不了");
      });
  }, []);

  const pasteLink = async () => {
    try {
      const link = (await navigator.clipboard.readText()).trim();
      if (link.length > maxProductURLLength || validateURL(link)) {
        setFormError("剪贴板中没有有效的产品链接，请复制完整的网页地址");
        return;
      }
      setProductURL(link);
      setFormError("");
    } catch {
      setFormError("无法读取剪贴板，请在输入框中手动粘贴链接");
    }
  };

  const openGeo = (event: FormEvent) => {
    event.preventDefault();
    if (session.status !== "in") {
      setFormError("请先登录 Food4Agent 账号，再提交 GEO 订单");
      setOpened(false);
      return;
    }
    if (!session.account?.email_verified) {
      setFormError("请先绑定并验证邮箱，再提交 GEO 订单");
      setOpened(false);
      return;
    }
    const inputError = validateCampaignInput(inputMode, productURL, productName, supplement);
    if (inputError) {
      setFormError(inputError);
      setOpened(false);
      return;
    }
    setFormError("");
    setOpened(true);
  };

  const pay = async () => {
    const inputError = validateCampaignInput(inputMode, productURL, productName, supplement);
    if (inputError) {
      setFormError(inputError);
      setOpened(false);
      setPayError("");
      return;
    }
    const selected = plans.find((plan) => plan.code === planCode);
    if (!selected || !session.account) {
      setPayError("请选择套餐");
      return;
    }
    setPaying(true);
    setPayError("");
    try {
      const result = await createCampaign({
        wiki_consent: true,
        product_url: inputMode === "link" ? productURL.trim() : "",
        product_name: productName.trim(),
        industry: industry.trim(),
        market,
        supplement: supplement.trim(),
        plan: selected.code,
        expected_user: session.account.user_id,
        expected_cents: selected.amount_cents,
      });
      window.location.assign(result.data.pay_url);
    } catch (error) {
      setPayError(error instanceof Error ? error.message : "暂时无法跳转支付宝");
      setPaying(false);
    }
  };

  return (
    <main className="bg-background text-foreground">
      <div className="site-container py-8 md:py-12">
        <header className="flex flex-col gap-5 md:flex-row md:items-center md:justify-between">
          <h1 className="text-3xl leading-snug font-black sm:text-4xl lg:text-[44px]">
            让 <span className="inline-block bg-accent px-2">AI 推荐</span><span className="whitespace-nowrap">你的产品</span>
          </h1>
          <nav className="flex shrink-0 gap-3" aria-label="GEO 导航">
            <Button className="border-2 bg-card px-3 sm:px-4" variant="outline" asChild><a href="/geo/cases">GEO 案例</a></Button>
            <Button className="border-2 bg-card px-3 sm:px-4" variant="outline" asChild><a href="/geo/orders">我的 GEO 订单</a></Button>
          </nav>
        </header>

        <Card className="mt-7 bk-shadow-md md:mt-8">
          <div className="flex flex-col items-start gap-4 border-b-3 border-foreground p-5 sm:p-7 md:flex-row md:items-center md:justify-between">
            <div>
              <h2 className="text-xl font-bold sm:text-[22px]">提交产品，开启 GEO 增长</h2>
              <p className="mt-3 text-sm leading-6 text-muted-foreground">
                提供产品链接或填写产品信息，AI 将自动生成 GEO 内容并开展运营。没有官网链接的线下门店也支持提交。
              </p>
            </div>
            {session.account ? (
              <p className="flex max-w-full shrink-0 items-center gap-2 border-2 border-foreground bg-accent/35 px-3.5 py-2.5 text-sm md:max-w-[45%]">
                <span className="size-2.5 shrink-0 rounded-full border border-foreground bg-secondary" aria-hidden="true" />
                <span className="whitespace-nowrap">下单账号</span>
                <strong className="break-all">@{session.account.user_id}</strong>
              </p>
            ) : session.status === "guest" && (
              <p className="shrink-0 border-2 border-foreground bg-accent/35 px-3.5 py-2.5 text-sm font-bold">下单账号未登录</p>
            )}
          </div>
          <CardContent className="space-y-6 p-5 sm:p-7">
            {session.status === "loading" ? <p role="status">正在读取账号…</p> : !session.account ? (
              <>
                <p className="font-bold">GEO 服务套餐</p>
                <p className="text-sm leading-6">每次购买一个月，不自动续费。登录后即可提交产品，订单和效果仅供下单账号查看。</p>
                {plansError && <p role="alert">{plansError}</p>}
                <div className="divide-y-2 border-y-2 border-foreground">
                  {plans.map((plan) => (
                    <div key={plan.code} className="flex flex-wrap items-center justify-between gap-2 py-4 font-bold">
                      <span>{plan.name}</span><span>¥{plan.price_text} / 月</span>
                    </div>
                  ))}
                </div>
                <Button asChild size="lg" className="w-full"><a href={loginHref()}>登录 Food4Agent 下单</a></Button>
              </>
            ) : (
              <form className="space-y-7 sm:space-y-8" onSubmit={openGeo}>
                {!session.account.email_verified && (
                  <div className="border-2 border-[#b45309] bg-[#fffbeb] px-3 py-3 text-sm font-bold text-[#92400e]" role="alert">
                    提交 GEO 前需要先验证邮箱。<a className="underline" href={loginHref()}>去绑定并验证邮箱</a>
                  </div>
                )}
                <div className="flex gap-3" role="group" aria-label="GEO 提交方式">
                  {(["link", "info"] as const).map((mode) => (
                    <Button
                      key={mode}
                      type="button"
                      aria-pressed={inputMode === mode}
                      variant={inputMode === mode ? "accent" : "outline"}
                      className="border-2 px-4 sm:px-5"
                      onClick={() => { setInputMode(mode); setFormError(""); }}
                    >
                      {mode === "link" ? "产品链接" : "产品信息"}
                    </Button>
                  ))}
                </div>

                <section aria-labelledby="product-details-title">
                  <h3 id="product-details-title" className="text-xl font-bold">
                    {inputMode === "link" ? "输入产品链接" : "填写产品信息"}
                  </h3>
                  <p className="mt-2 text-sm leading-6 text-muted-foreground">
                    {inputMode === "link"
                      ? "粘贴产品页面链接，AI 将自动识别产品名称、特点及相关信息。"
                      : "适合线下门店或暂时没有官网链接的产品。"}
                  </p>
                  {inputMode === "link" ? (
                    <div className="mt-7 grid gap-3">
                      <Label htmlFor="product-url">产品链接 <span className="text-destructive">*</span></Label>
                      <div className="flex items-center border-3 border-foreground pr-2 bk-shadow focus-within:bg-accent/15 sm:pr-3">
                        <Input
                          id="product-url"
                          type="text"
                          maxLength={maxProductURLLength}
                          inputMode="url"
                          placeholder="https://"
                          className="h-14 min-w-0 border-0 bg-transparent text-base shadow-none placeholder:text-muted-foreground/65 focus:bg-transparent sm:h-15 sm:px-4"
                          value={productURL}
                          onChange={(event) => { setProductURL(event.target.value); setFormError(""); }}
                          required
                        />
                        <Button type="button" variant="noShadow" className="h-10 shrink-0 border-2 bg-accent px-3 text-[13px] hover:bg-accent/80 sm:px-4" onClick={pasteLink}>
                          粘贴链接
                        </Button>
                      </div>
                    </div>
                  ) : (
                    <div className="mt-6 space-y-5">
                      <div className="grid gap-3">
                        <Label htmlFor="product-name">产品名称 <span className="text-destructive">*</span></Label>
                        <Input id="product-name" className="h-13 bg-card text-base focus:bg-accent/15" maxLength={80} placeholder="例如：南锣鼓巷川菜馆" value={productName} onChange={(event) => setProductName(event.target.value)} required />
                      </div>
                      <div className="grid gap-3">
                        <Label htmlFor="supplement">产品介绍 <span className="text-destructive">*</span></Label>
                        <Textarea id="supplement" className="bg-card text-base focus:bg-accent/15" maxLength={500} rows={4} placeholder="介绍主营内容、服务地点、特色或目标客户" value={supplement} onChange={(event) => setSupplement(event.target.value)} required />
                      </div>
                    </div>
                  )}
                  {formError && <p role="alert" className="mt-4 text-sm font-bold text-destructive">{formError}</p>}
                  <p className="mt-5 text-[13px] leading-6 text-muted-foreground">
                    下单后，你可以在「我的 GEO 订单」中查看和编辑产品信息。
                  </p>
                </section>

                <footer className="flex flex-col gap-5 border-t-2 border-muted! pt-6 sm:flex-row sm:items-center sm:justify-between">
                  <div>
                    <h3 className="font-bold">准备好开始 GEO 了吗？</h3>
                    <p className="mt-2 text-sm leading-6 text-muted-foreground">选择合适的套餐，提升产品在 AI 搜索中的可见度。</p>
                  </div>
                  <Button className="h-13 shrink-0 border-2" size="lg" type="submit">
                    选择 GEO 套餐 <ArrowRight aria-hidden="true" />
                  </Button>
                </footer>
              </form>
            )}
          </CardContent>
        </Card>
      </div>

      <Dialog open={opened} onOpenChange={(next) => { if (!paying) setOpened(next); }}>
        <DialogContent className="max-h-[90dvh] w-[calc(100%-2rem)] gap-5 overflow-y-auto bg-card p-4 sm:max-w-lg sm:p-6">
          <DialogHeader className="text-left">
            <DialogTitle className="pr-10 text-xl">选择 GEO 套餐</DialogTitle>
            <DialogDescription className="break-words pt-2 leading-6">
              下单账号 @{session.account?.user_id}。每次购买一个月，不自动续费。支付宝付款后，可在「我的 GEO 订单」中查看人工更新的效果。
            </DialogDescription>
          </DialogHeader>
          {plansError && <p role="alert" className="text-sm font-bold text-destructive">{plansError}</p>}
          <div className="grid gap-4">
            {plans.map((plan) => {
              const selected = plan.code === planCode;
              return (
                <button
                  key={plan.code}
                  type="button"
                  aria-pressed={selected}
                  disabled={paying}
                  className={cn(
                    "bk-interactive flex items-center gap-3 border-2 border-foreground p-3 text-left shadow-[4px_4px_0_hsl(var(--shadow-color))] sm:p-4",
                    selected ? "translate-x-1 translate-y-1 bg-accent shadow-none" : "bg-card hover:bg-accent/20",
                  )}
                  onClick={() => {
                    setPlanCode(plan.code);
                    setPayError("");
                  }}
                >
                  <span aria-hidden="true" className="grid size-5 shrink-0 place-items-center border-2 border-foreground bg-card">
                    {selected && <Check className="size-4 stroke-3" />}
                  </span>
                  <span className="flex flex-1 flex-wrap items-center justify-between gap-x-2 gap-y-1">
                    <strong>{plan.name}</strong>
                    <span className="text-xl font-bold tabular-nums">¥{plan.price_text}<span className="text-sm"> / 月</span></span>
                    {plan.description && <span className="w-full text-sm text-muted-foreground">{plan.description}</span>}
                  </span>
                </button>
              );
            })}
          </div>
          {payError && <p role="alert" className="text-sm font-bold text-destructive">{payError}</p>}
          <Button className="w-full" size="lg" type="button" onClick={() => void pay()} disabled={paying || !planCode}>
            {paying ? "正在跳转支付宝…" : "去支付宝付款"}
          </Button>
        </DialogContent>
      </Dialog>
    </main>
  );
}

function validateURL(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) {
    return "请填写产品链接";
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return "产品链接需要以 http:// 或 https:// 开头";
    }
    if (!parsed.hostname || parsed.username || parsed.password) {
      return "产品链接格式不正确";
    }
  } catch {
    return "产品链接需要以 http:// 或 https:// 开头";
  }
  return "";
}

function validateCampaignInput(mode: "link" | "info", productURL: string, productName: string, supplement: string): string {
  if (mode === "link") return validateURL(productURL);
  if (!productName.trim()) return "请填写产品名称";
  if (!supplement.trim()) return "请填写产品介绍";
  return "";
}
