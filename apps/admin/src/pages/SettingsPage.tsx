import { useCallback, useEffect, useMemo, useState } from "react";
import { DeleteOutlined, EditOutlined, KeyOutlined, MailOutlined, PlusOutlined, ReloadOutlined, SaveOutlined, SettingOutlined } from "@ant-design/icons";
import { App, Button, Card, Checkbox, Form, Input, Modal, Popconfirm, Space, Table, Tag, Typography } from "antd";
import type { SystemSetting } from "../lib/api";
import { deleteAdminSetting, fetchAdminSettings, saveAdminSetting } from "../lib/api";

type SettingForm = Pick<SystemSetting, "key" | "value" | "description" | "is_secret">;

const mailKeys = ["SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASSWORD"];
const groupFor = (key: string) => key.startsWith("geo.price.") ? "GEO 套餐价格" : mailKeys.includes(key) ? "邮件发送" : key.startsWith("agent.") ? "Agent API" : "其他配置";
const groupIcon = (group: string) => group === "邮件发送" ? <MailOutlined /> : group === "Agent API" ? <KeyOutlined /> : <SettingOutlined />;

export default function SettingsPage() {
  const { message } = App.useApp();
  const [items, setItems] = useState<SystemSetting[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<SystemSetting | null>(null);
  const [form] = Form.useForm<SettingForm>();

  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      const result = await fetchAdminSettings();
      setItems(result.data.items.sort((a, b) => mailKeys.indexOf(a.key) - mailKeys.indexOf(b.key)));
    } catch (caught) {
      message.error(caught instanceof Error ? caught.message : "系统配置暂时无法读取");
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => { void refresh(); }, [refresh]);

  const groups = useMemo(() => Array.from(new Set(items.map((item) => groupFor(item.key)))), [items]);
  const openEditor = (item?: SystemSetting) => {
    setEditing(item ?? null);
    form.setFieldsValue(item ? { key: item.key, value: item.value, description: item.description, is_secret: item.is_secret } : { key: "", value: "", description: "", is_secret: false });
    setModalOpen(true);
  };
  const save = async () => {
    const values = await form.validateFields();
    try {
      await saveAdminSetting(values);
      message.success("配置已保存");
      setModalOpen(false);
      await refresh();
    } catch (caught) {
      message.error(caught instanceof Error ? caught.message : "保存失败");
    }
  };
  const remove = async (key: string) => {
    try {
      await deleteAdminSetting(key);
      message.success("配置已删除");
      await refresh();
    } catch (caught) {
      message.error(caught instanceof Error ? caught.message : "删除失败");
    }
  };

  return (
    <div className="admin-page settings-page">
      <div className="page-heading">
        <div>
          <Typography.Text className="eyebrow">CONTROL CENTER / CONFIGURATION</Typography.Text>
          <Typography.Title level={2}>系统配置</Typography.Title>
          <Typography.Paragraph type="secondary">配置保存在 SQLite 键值表中，邮件收件地址由 Agent 每次请求传入。</Typography.Paragraph>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => void refresh()} loading={loading}>刷新</Button>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => openEditor()}>新增配置</Button>
        </Space>
      </div>
      <Card className="settings-note" bordered={false}>
        <Typography.Text strong>邮件发送只需要四项发件参数</Typography.Text>
        <Typography.Text type="secondary"> SMTP_HOST 只填主机名，SMTP_PORT 默认为 465。SMTP_USER 同时用作登录账号和发件邮箱，SMTP_PASSWORD 填写密码或授权码。</Typography.Text>
      </Card>
      {groups.map((group) => <Card key={group} bordered={false} className="table-card setting-group" title={<Space>{groupIcon(group)}{group}</Space>}>
        <Table<SystemSetting> rowKey="key" loading={loading} dataSource={items.filter((item) => groupFor(item.key) === group)} pagination={false} columns={[
          { title: "配置键", dataIndex: "key", width: 230, render: (value: string) => <Typography.Text code>{value}</Typography.Text> },
          { title: "说明", dataIndex: "description", render: (value: string) => value || <Typography.Text type="secondary">—</Typography.Text> },
          { title: "当前值", dataIndex: "value", width: 240, render: (value: string, item: SystemSetting) => value ? (item.is_secret ? <Typography.Text type="secondary">••••••••</Typography.Text> : <Typography.Text ellipsis={{ tooltip: value }}>{value}</Typography.Text>) : <Tag color="warning">未配置</Tag> },
          { title: "操作", key: "actions", width: 150, render: (_: unknown, item: SystemSetting) => <Space><Button type="link" icon={<EditOutlined />} onClick={() => openEditor(item)}>编辑</Button>{!mailKeys.includes(item.key) && <Popconfirm title="删除这项配置？" onConfirm={() => void remove(item.key)}><Button type="link" danger icon={<DeleteOutlined />}>删除</Button></Popconfirm>}</Space> },
        ]} />
      </Card>)}
      {!items.length && !loading && <Card bordered={false}><Typography.Text type="secondary">暂无配置，请新增一个键值对。</Typography.Text></Card>}
      <Modal title={editing ? "编辑系统配置" : "新增系统配置"} open={modalOpen} onCancel={() => setModalOpen(false)} onOk={() => void save()} okText="保存" cancelText="取消" okButtonProps={{ icon: <SaveOutlined /> }} destroyOnClose>
        <Form form={form} layout="vertical" requiredMark={false} initialValues={{ is_secret: false }}>
          <Form.Item label="配置键" name="key" rules={[{ required: true, message: "请输入配置键" }]} extra="使用稳定的英文键名，例如 agent.api_key。">
            <Input disabled={Boolean(editing)} placeholder="agent.api_key" />
          </Form.Item>
          <Form.Item label="配置值" name="value">
            {editing?.is_secret || !editing ? <Input.Password visibilityToggle placeholder="填写实际值" /> : <Input />}
          </Form.Item>
          <Form.Item label="说明" name="description"><Input.TextArea rows={2} placeholder="这个配置用于什么" /></Form.Item>
          <Form.Item name="is_secret" valuePropName="checked" hidden={editing?.key === "SMTP_PASSWORD"}><Checkbox>敏感值（页面只显示掩码）</Checkbox></Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
