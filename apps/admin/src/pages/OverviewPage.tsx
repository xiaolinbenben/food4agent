import { useCallback, useEffect, useState } from "react";
import { CheckCircleOutlined, ReloadOutlined, SearchOutlined, TeamOutlined, WarningOutlined } from "@ant-design/icons";
import { Alert, Button, Card, Empty, Input, Space, Statistic, Table, Tag, Typography } from "antd";
import type { AdminUser } from "../lib/api";
import { fetchAdminUsers, fetchHealth } from "../lib/api";

const dateFormatter = new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium", timeStyle: "short" });

export default function OverviewPage({ username }: { username: string }) {
  const [state, setState] = useState<"loading" | "online" | "offline">("loading");
  const [message, setMessage] = useState("");
  const [items, setItems] = useState<AdminUser[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [query, setQuery] = useState("");
  const [input, setInput] = useState("");
  const [loadingUsers, setLoadingUsers] = useState(true);
  const [usersError, setUsersError] = useState("");

  const refresh = useCallback(async (nextPage = page, nextQuery = query) => {
    setState("loading");
    setLoadingUsers(true);
    setMessage("");
    setUsersError("");
    const health = await fetchHealth().catch((error: unknown) => {
      setState("offline");
      setMessage(error instanceof Error ? error.message : "服务不可用");
      return null;
    });
    if (health) setState(health.data.status === "ok" ? "online" : "offline");

    try {
      const result = await fetchAdminUsers({ page: nextPage, pageSize: 20, query: nextQuery });
      setItems(result.data.items);
      setTotal(result.data.total);
      setPage(result.data.page);
    } catch (error) {
      setUsersError(error instanceof Error ? error.message : "用户列表暂时无法读取");
    } finally {
      setLoadingUsers(false);
      setState((current) => current === "loading" ? "offline" : current);
    }
  }, [page, query]);

  useEffect(() => { void refresh(1, ""); }, []);

  const submitSearch = () => {
    setQuery(input);
    void refresh(1, input);
  };

  return (
    <div className="admin-page users-page">
      <div className="page-heading">
        <div>
          <Typography.Text className="eyebrow">WORKSPACE / OVERVIEW</Typography.Text>
          <Typography.Title level={2}>项目概览</Typography.Title>
          <Typography.Paragraph type="secondary">当前登录 {username}，下面是服务状态和注册用户目录。</Typography.Paragraph>
        </div>
        <Button icon={<ReloadOutlined />} onClick={() => void refresh()} loading={state === "loading" || loadingUsers}>刷新</Button>
      </div>

      <div className="overview-stats">
        <Card bordered={false} className="user-summary">
          <Statistic title="注册用户总数" value={total} prefix={<TeamOutlined />} />
        </Card>
        <Card bordered={false} className="status-card compact-status" title="应用状态" extra={state === "online" ? <Tag color="success" icon={<CheckCircleOutlined />}>运行正常</Tag> : <Tag color="warning" icon={<WarningOutlined />}>{state === "loading" ? "检查中" : "暂不可用"}</Tag>}>
          <Typography.Text type="secondary">Gin 服务 · GET /healthz</Typography.Text>
          {message && <Alert className="status-alert" type="warning" showIcon message={message} />}
        </Card>
      </div>

      <Card bordered={false} className="table-card" title="注册用户" extra={<Space.Compact><Input allowClear value={input} onChange={(event) => setInput(event.target.value)} onPressEnter={submitSearch} placeholder="搜索用户 ID、昵称或邮箱" /><Button type="primary" icon={<SearchOutlined />} onClick={submitSearch}>搜索</Button></Space.Compact>}>
        <Table<AdminUser>
          rowKey="id"
          loading={loadingUsers}
          dataSource={items}
          locale={{ emptyText: <Empty description="还没有注册用户" /> }}
          pagination={{ current: page, pageSize: 20, total, showSizeChanger: false, onChange: (nextPage) => void refresh(nextPage) }}
          columns={[
            { title: "用户 ID", dataIndex: "user_id", render: (value: string) => <Typography.Text strong>{value}</Typography.Text> },
            { title: "昵称", dataIndex: "nickname", render: (value: string) => value || <Typography.Text type="secondary">未设置</Typography.Text> },
            { title: "邮箱", dataIndex: "email", render: (value: string) => value || <Tag bordered={false}>未填写</Tag> },
            { title: "注册时间", dataIndex: "created_at", render: (value: string) => dateFormatter.format(new Date(value)) },
          ]}
        />
        {usersError && <Typography.Text type="danger">{usersError}</Typography.Text>}
      </Card>
    </div>
  );
}
