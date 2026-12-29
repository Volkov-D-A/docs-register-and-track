import React from 'react';
import { Avatar, Dropdown, Layout, Space, Typography } from 'antd';
import { InfoCircleOutlined, LogoutOutlined, UserOutlined } from '@ant-design/icons';

import HeaderLandscape from './HeaderLandscape';

const { Header } = Layout;
const { Text } = Typography;

type AppHeaderProps = {
    token: any;
    userName?: string;
    sectionsPending?: boolean;
    onAboutModalOpen: () => void;
    onUserMenu: (key: string) => void;
};

const userMenuItems = [
    {
        key: 'profile',
        icon: <UserOutlined />,
        label: 'Профиль',
    },
    {
        key: 'about',
        icon: <InfoCircleOutlined />,
        label: 'О программе',
    },
    {
        type: 'divider' as const,
    },
    {
        key: 'logout',
        icon: <LogoutOutlined />,
        label: 'Выйти',
        danger: true,
    },
];

const AppHeader: React.FC<AppHeaderProps> = ({
    token,
    userName,
    sectionsPending,
    onAboutModalOpen,
    onUserMenu,
}) => (
    <Header style={{
        backgroundColor: token.colorBgContainer,
        padding: '0 24px',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'flex-end',
        borderBottom: `1px solid ${token.colorBorderSecondary}`,
    }}>
        <HeaderLandscape />
        <Space size="middle">
            {sectionsPending && <Text type="secondary" role="status">Обновляем доступность разделов…</Text>}
            <Dropdown menu={{ items: userMenuItems, onClick: ({ key }) => key === 'about' ? onAboutModalOpen() : onUserMenu(key) }} placement="bottomRight">
                <Space style={{ cursor: 'pointer' }}>
                    <Avatar icon={<UserOutlined />} style={{ backgroundColor: token.colorPrimary }} />
                    <Text>{userName}</Text>
                </Space>
            </Dropdown>
        </Space>
    </Header>
);

export default AppHeader;
