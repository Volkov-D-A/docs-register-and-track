import type { UserNameValues } from '../components/UserNameFields';
import { create } from 'zustand';
import { Login, Logout, ChangePassword, ChangeRequiredPassword, UpdateProfile, GetSessionState } from '../../wailsjs/go/services/AuthService';
import { models, serverclient } from '../../wailsjs/go/models';
import { useDraftLinkStore } from './useDraftLinkStore';
import { useRegisterDocumentStore } from './useRegisterDocumentStore';
import { resetCurrentAccessSummaryCache } from './accessSummaryCache';
import { formatAppError, getAppErrorCode } from '../utils/appError';

/**
 * Интерфейс, описывающий подразделение пользователя.
 */
interface Department {
    id: string;
    name: string;
}

/**
 * Интерфейс, описывающий пользователя системы.
 */
interface User extends UserNameValues {
    id: string;
    login: string;
    fullName: string;
    isDocumentParticipant: boolean;
    systemPermissions: string[];
    department?: Department;
}

const formatAuthError = (err: unknown): string => {
    if (getAppErrorCode(err) === 'USER_LOCKED') {
        return formatAppError(err);
    }
    return formatAppError(err, 'Ошибка входа');
};

/**
 * Интерфейс хранилища состояния аутентификации.
 */
interface AuthState {
    birthdayGreeting: boolean;
    dismissBirthdayGreeting: () => void;
    sessionRevision: number;
    authAttempt: number;
    sessionEnded: (state: serverclient.SessionState) => void;
    user: User | null;
    isAuthenticated: boolean;
    isLoading: boolean;
    error: string | null;

    login: (username: string, password: string) => Promise<boolean>;
    logout: () => Promise<void>;
    changePassword: (oldPassword: string, newPassword: string) => Promise<void>;
    changeRequiredPassword: (login: string, oldPassword: string, newPassword: string) => Promise<void>;
    updateProfile: (values: UserNameValues & { login: string }) => Promise<void>;
    clearError: () => void;
    hasSystemPermission: (permission: string) => boolean;
}

/**
 * Хранилище состояния аутентификации Zustand.
 */
const clearSessionData = () => {
    useDraftLinkStore.getState().clearDraftLink();
    useRegisterDocumentStore.getState().clearRequest();
    resetCurrentAccessSummaryCache();
};

export const useAuthStore = create<AuthState>((set, get) => ({
    birthdayGreeting: false,
    dismissBirthdayGreeting: () => set({ birthdayGreeting: false }),
    sessionRevision: 0,
    authAttempt: 0,
    sessionEnded: (state) => {
        if (state.authenticated || state.revision <= get().sessionRevision) return;
        clearSessionData();
        set({ sessionRevision: state.revision, user: null, birthdayGreeting: false, isAuthenticated: false,
            isLoading: false, error: state.reason === 'logout' ? null : 'Сессия завершена. Войдите снова.' });
    },
    user: null,
    isAuthenticated: false,
    isLoading: false,
    error: null,

    login: async (username: string, password: string) => {
        const attempt = get().authAttempt + 1;
        const revision = get().sessionRevision;
        set({ authAttempt: attempt, isLoading: true, error: null });
        try {
            const user = await Login(username, password);
            const session = await GetSessionState();
            if (get().authAttempt !== attempt) return false;
            if (!session.authenticated || session.userId !== user.id || session.revision < get().sessionRevision) {
                get().sessionEnded(session);
                set({ isLoading: false });
                return false;
            }
            clearSessionData();
            const systemPermissions = user.systemPermissions || [];

            set({
                user: {
                    id: user.id,
                    login: user.login, position: user.position,
                    fullName: user.fullName,
                    lastName: user.lastName, firstName: user.firstName, patronymic: user.patronymic, noPatronymic: user.noPatronymic,
                    isDocumentParticipant: user.isDocumentParticipant ?? false,
                    systemPermissions,
                    department: user.department ? {
                        id: user.department.id,
                        name: user.department.name,
                    } : undefined,
                },
                birthdayGreeting: !!user.birthdayGreeting,
                isAuthenticated: true,
                sessionRevision: session.revision,
                error: null,
                isLoading: false,
            });
            return true;
        } catch (err: unknown) {
            if (get().authAttempt !== attempt || get().sessionRevision !== revision) return false;
            if (getAppErrorCode(err) === 'PASSWORD_CHANGE_REQUIRED') {
                set({ error: null, isLoading: false });
                throw err;
            }
            set({ error: formatAuthError(err), isLoading: false });
            return false;
        }
    },

    logout: async () => {
        // Clear immediately, even if revocation is slow or the network is down.
        clearSessionData();
        set({ authAttempt: get().authAttempt + 1, user: null, birthdayGreeting: false, isAuthenticated: false, isLoading: false, error: null });
        try {
            await Logout();
        } catch (err) {
            console.error('Logout error:', err);
        }
    },

    changePassword: async (oldPassword: string, newPassword: string) => {
        const revision = get().sessionRevision;
        const attempt = get().authAttempt;
        set({ isLoading: true, error: null });
        try {
            await ChangePassword(oldPassword, newPassword);
            get().sessionEnded(await GetSessionState());
        } catch (err: unknown) {
            // A transport failure may follow a committed password change. Read
            // local state as well as listening for events, which are not durable.
            try { get().sessionEnded(await GetSessionState()); } catch { /* event remains the primary notification */ }
            if (get().sessionRevision === revision && get().authAttempt === attempt) {
                set({ error: formatAppError(err, 'Ошибка смены пароля'), isLoading: false });
            }
            throw err;
        }
    },

    changeRequiredPassword: async (login: string, oldPassword: string, newPassword: string) => {
        const attempt = get().authAttempt;
        const revision = get().sessionRevision;
        set({ isLoading: true, error: null });
        try {
            await ChangeRequiredPassword(login, oldPassword, newPassword);
            if (get().authAttempt === attempt && get().sessionRevision === revision) set({ isLoading: false });
        } catch (err: unknown) {
            if (get().authAttempt === attempt && get().sessionRevision === revision) {
                set({ error: formatAppError(err, 'Ошибка смены пароля'), isLoading: false });
            }
            throw err;
        }
    },

    updateProfile: async (values) => {
        const revision = get().sessionRevision;
        const attempt = get().authAttempt;
        set({ isLoading: true, error: null });
        try {
            const req = models.UpdateProfileRequest.createFrom({ ...values,
                patronymic: values.noPatronymic ? '' : (values.patronymic || ''), noPatronymic: !!values.noPatronymic });
            const updated = await UpdateProfile(req);
            if (get().sessionRevision !== revision || get().authAttempt !== attempt) return;

            // Обновляем данные пользователя в store
            const { user } = get();
            if (user) {
                set({ user: { ...user, ...updated }, isLoading: false });
            } else {
                set({ isLoading: false });
            }
        } catch (err: unknown) {
            if (get().sessionRevision === revision && get().authAttempt === attempt) {
                set({ error: formatAppError(err, 'Ошибка обновления профиля'), isLoading: false });
            }
            throw err;
        }
    },

    clearError: () => set({ error: null }),

    hasSystemPermission: (permission: string) => {
        const { user } = get();
        return user?.systemPermissions?.includes(permission) ?? false;
    },
}));
