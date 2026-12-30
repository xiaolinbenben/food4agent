import { useEffect, useState } from "react";
import { App as AntApp, Button, Card, ConfigProvider, Form, Input, Layout, Typography, theme } from "antd";
import { AppstoreOutlined, AlipayCircleOutlined, SettingOutlined, FolderOutlined, UnorderedListOutlined } from "@ant-design/icons";
import { ProLayout } from "@ant-design/pro-components";
import { fetchSession, login, logout } from "./lib/api";
import { OperationsPage, JobsPage, WikiPage } from "./pages/OperationsPage";
import OverviewPage from "./pages/OverviewPage";
import SkillsPage from "./pages/SkillsPage";
import SettingsPage from "./pages/SettingsPage";
import PaymentPage from "./pages/PaymentPage";
import CampaignsPage from "./pages/CampaignsPage";

const routes = {
  path: "/admin",
  routes: [
    { path: "/admin/", name: "项目概览", icon: <AppstoreOutlined /> },
    { path: "/admin/operations", component: OperationsPage, name: "运营概览", icon: <AppstoreOutlined /> },
    { path: "/admin/wiki", component: WikiPage, name: "Wiki 管理", icon: <FolderOutlined /> },
    { path: "/admin/jobs", component: JobsPage, name: "Agent 管理", icon: <UnorderedListOutlined /> },
    { path: "/admin/skills", component: SkillsPage, name: "Skill 管理", icon: <FolderOutlined /> },
    { path: "/admin/settings", component: SettingsPage, name: "系统配置", icon: <SettingOutlined /> },
    { path: "/admin/payment", component: PaymentPage, name: "支付配置", icon: <AlipayCircleOutlined /> },
    { path: "/admin/geo", component: CampaignsPage, name: "GEO 订单", icon: <UnorderedListOutlined /> },
  ],
};

export default function App() {
  const [ready, setReady] = useState(false);
  const [username, setUsername] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [path, setPath] = useState(() => window.location.pathname === "/admin" ? "/admin/" : window.location.pathname);

  useEffect(() => {
    fetchSession()
      .then((result) => setUsername(result.data.username))
      .catch(() => setUsername(""))
      .finally(() => setReady(true));
  }, []);

  useEffect(() => {
    const onPopState = () => setPath(window.location.pathname);
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  }, []);

  const signIn = async (values: { username: string; password: string }) => {
    setSubmitting(true);
    setError("");
    try {
      const result = await login(values.username, values.password);
      setUsername(result.data.username);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "登录失败");
    } finally {
      setSubmitting(false);
    }
  };

  const signOut = async () => {
    await logout();
    setUsername("");
  };

  const navigate = (nextPath: string) => {
    window.history.pushState({}, "", nextPath);
    setPath(nextPath);
  };

  const Page = routes.routes.find(route => route.path === path)?.component;

  return (
    <ConfigProvider button={{ autoInsertSpace: false }} theme={{ algorithm: theme.defaultAlgorithm, token: { colorPrimary: "#1677ff", borderRadius: 6 } }}>
      <AntApp>
        {!ready ? null : username ? (
          <ProLayout
            title="food4agent"
            logo={false}
            route={routes}
            location={{ pathname: path }}
            fixSiderbar
            menuItemRender={(item, dom) => <a href={item.path} onClick={(event) => { event.preventDefault(); navigate(item.path ?? "/admin/"); }}>{dom}</a>}
            headerTitleRender={(logo, title) => <span className="header-title">{logo}{title}</span>}
            actionsRender={() => [
              <Button key="logout" type="text" onClick={() => void signOut()}>退出</Button>,
            ]}
          >
            <Layout.Content className="admin-content">
              {Page ? <Page /> : <OverviewPage username={username} />}
            </Layout.Content>
          </ProLayout>
        ) : (
          <main className="login-page">
            <Card className="login-card" title="food4agent 管理后台">
              <Typography.Paragraph type="secondary">登录后可管理公共技能、注册用户和系统配置。</Typography.Paragraph>
              <Form layout="vertical" onFinish={(values) => void signIn(values)} requiredMark={false}>
                <Form.Item label="账号" name="username" rules={[{ required: true, message: "请填写账号" }]}>
                  <Input autoComplete="username" />
                </Form.Item>
                <Form.Item label="密码" name="password" rules={[{ required: true, message: "请填写密码" }]}>
                  <Input.Password autoComplete="current-password" />
                </Form.Item>
                {error && <Typography.Paragraph type="danger">{error}</Typography.Paragraph>}
                <Button type="primary" htmlType="submit" loading={submitting} block>登录</Button>
              </Form>
            </Card>
          </main>
        )}
      </AntApp>
    </ConfigProvider>
  );
}
