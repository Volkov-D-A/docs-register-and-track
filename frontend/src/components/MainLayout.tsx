import React, { useState } from 'react';
import { Layout, theme as antdTheme } from 'antd';
import { useAuthStore } from '../store/useAuthStore';
import AboutProgramModal from './AboutProgramModal';
import { models } from '../../wailsjs/go/models';
import { useCurrentAccessSummary } from '../hooks/useCurrentAccessSummary';
import { useAppTheme } from '../theme/useAppTheme';
import { useBrandName } from '../hooks/useBrandName';
import { useSeason } from '../hooks/useSeason';
import { useUserEventsSync } from '../hooks/useUserEventsSync';
import AppHeader from './layout/AppHeader';
import AppSidebar from './layout/AppSidebar';
import RegisterDocumentAction from './layout/RegisterDocumentAction';
import { shortUserName } from '../utils/shortUserName';

const { Content } = Layout;

interface MainLayoutProps {
    children: React.ReactNode;
    currentPage: string;
    onPageChange: (page: string) => void;
    isAboutModalOpen: boolean;
    onAboutModalOpen: () => void;
    onAboutModalClose: () => void;
    release: models.ReleaseNote | null;
}

const MainLayout: React.FC<MainLayoutProps> = ({
    children,
    currentPage,
    onPageChange,
    isAboutModalOpen,
    onAboutModalOpen,
    onAboutModalClose,
    release,
}) => {
    const { user, logout } = useAuthStore();
    const { theme: appTheme } = useAppTheme();
    const { token } = antdTheme.useToken();
    const [isSidebarExpanded, setIsSidebarExpanded] = useState(false);
    const brandName = useBrandName(!!user);
    const season = useSeason();
    const {
        sections,
        summary,
        hasDeadlineAccess,
        registrationKinds: availableRegistrationKinds,
        loading: registrationKindsLoading,
        ready: accessReady,
    } = useCurrentAccessSummary();
    useUserEventsSync(hasDeadlineAccess);
    const canRegisterDocuments = accessReady && availableRegistrationKinds.length > 0;

    const handleUserMenu = (key: string) => {
        if (key === 'logout') {
            logout();
        } else if (key === 'profile') {
            onPageChange('profile');
        }
    };

    return (
        <Layout data-season={season} style={{ height: '100vh', background: token.colorBgLayout }}>
            <AppSidebar
                appTheme={appTheme}
                token={token}
                brandName={brandName}
                currentPage={currentPage}
                sections={sections}
                hasDeadlineAccess={hasDeadlineAccess}
                expanded={isSidebarExpanded}
                onExpandedChange={setIsSidebarExpanded}
                onPageChange={onPageChange}
            />

            <Layout style={{ height: '100vh', overflow: 'hidden', background: token.colorBgLayout }}>
                <AppHeader
                    sectionsPending={summary?.sectionsPending}
                    token={token}
                    userName={user ? shortUserName(user) : undefined}
                    onAboutModalOpen={onAboutModalOpen}
                    onUserMenu={handleUserMenu}
                />

                <Content style={{ overflowY: 'auto', padding: 24, height: 'calc(100vh - 64px)' }}>
                    <div style={{ background: token.colorBgContainer, padding: 24, borderRadius: token.borderRadiusLG, minHeight: '100%' }}>
                        {children}
                    </div>
                </Content>
            </Layout>

            {canRegisterDocuments && (
                <RegisterDocumentAction
                    availableKinds={availableRegistrationKinds}
                    loading={registrationKindsLoading}
                    onPageChange={onPageChange}
                />
            )}
            <AboutProgramModal open={isAboutModalOpen} onClose={onAboutModalClose} release={release} />
        </Layout>
    );
};

export default MainLayout;
