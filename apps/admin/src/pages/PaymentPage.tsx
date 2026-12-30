import { useEffect, useState } from "react";
import { AlipayCircleOutlined } from "@ant-design/icons";
import { Alert, App, Button, Card, Form, Input, Space, Tag, Typography } from "antd";
import { fetchPayment, savePayment, type PaymentConfig, type PaymentState } from "../lib/api";

type Values = PaymentConfig & { private_key?: string };

// Password inputs remove line breaks. Extract the DER payload before pasting a multiline PEM.
function normalizePrivateKey(value: string) {
  return value.replace(/-----BEGIN (?:RSA )?PRIVATE KEY-----|-----END (?:RSA )?PRIVATE KEY-----/g, "").replace(/\s/g, "");
}

export default function PaymentPage() {
  const { message } = App.useApp();
  const [form] = Form.useForm<Values>();
  const [state, setState] = useState<PaymentState>();
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const origin = Form.useWatch("public_url", form)?.trim().replace(/\/+$/, "") ?? "";

  useEffect(() => {
    let active = true;
    fetchPayment().then(({ data }) => {
      if (!active) return;
      setState(data);
      form.setFieldsValue(data.config);
    }).catch((err) => {
      if (active) setError(err instanceof Error ? err.message : "读取支付配置失败");
    });
    return () => { active = false; };
  }, [form]);

  async function save(values: Values) {
    setSaving(true);
    setError("");
    try {
      const { data } = await savePayment(values);
      setState(data);
      form.setFieldsValue({ ...data.config, private_key: "" });
      message.success("支付配置已保存，立即生效");
    } catch (err) {
      setError(err instanceof Error ? err.message : "支付配置保存失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="admin-page">
      <div className="page-heading">
        <div>
          <Typography.Text className="eyebrow">CONTROL CENTER / PAYMENT</Typography.Text>
          <Typography.Title level={2}>支付配置</Typography.Title>
          <Typography.Text type="secondary">GEO 订单使用支付宝电脑网站支付。套餐价格可在「系统配置」中调整。</Typography.Text>
        </div>
      </div>
      <Card style={{ maxWidth: 840 }} title={<Space><AlipayCircleOutlined />支付宝 · RSA2</Space>}
        extra={state && <Tag color={state.configured ? "success" : "warning"}>{state.configured ? "已配置" : "未配置"}</Tag>}>
        <Form form={form} layout="vertical" onFinish={save} disabled={!state || saving} autoComplete="off">
          <Form.Item label="应用 APP ID" name="app_id" rules={[{ required: true, whitespace: true, message: "请填写应用 APP ID" }]}>
            <Input placeholder="支付宝开放平台中的应用 ID" />
          </Form.Item>
          <Form.Item label="应用私钥" name="private_key" normalize={normalizePrivateKey} dependencies={["app_id"]}
            extra={state?.configured ? "私钥已加密保存。留空沿用原私钥，更换应用时需要重新填写。" : "支持 PEM 或 Base64 格式。保存后不再显示。"}
            rules={[({ getFieldValue }) => ({
              required: !state?.configured || getFieldValue("app_id") !== state.config.app_id,
              whitespace: true, message: "请填写应用私钥",
            })]}>
            <Input.Password autoComplete="new-password" placeholder={state?.configured ? "已保存，留空保持不变" : "粘贴应用私钥"} />
          </Form.Item>
          <Form.Item label="支付宝公钥" name="public_key" rules={[{ required: true, whitespace: true, message: "请填写支付宝公钥" }]}>
            <Input.TextArea rows={4} placeholder="粘贴支付宝提供的 RSA2 公钥" />
          </Form.Item>
          <Form.Item label="支付宝网关" name="gateway" rules={[{ required: true, message: "请填写支付宝网关" }]}>
            <Input />
          </Form.Item>
          <Form.Item label="站点地址" name="public_url" rules={[{ required: true, message: "请填写 HTTPS 站点地址" }]}>
            <Input />
          </Form.Item>
          {origin && <Alert type="info" message="自动生成的回调地址" style={{ marginBottom: 20 }} description={
            <div style={{ overflowWrap: "anywhere" }}>
              异步通知　<Typography.Text copyable>{origin + "/api/geo/payment/alipay/notify"}</Typography.Text><br />
              付款回跳　<Typography.Text copyable>{origin + "/api/geo/pay/return"}</Typography.Text>
            </div>
          } />}
          {error && <Alert type="error" showIcon message={error} style={{ marginBottom: 16 }} />}
          <Button htmlType="submit" type="primary" loading={saving}>保存支付配置</Button>
        </Form>
      </Card>
    </div>
  );
}
