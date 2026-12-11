type GreetingUser = {
    firstName: string;
    patronymic: string;
    noPatronymic: boolean;
};

const greetingIcons = {
    'Доброй ночи': '🌙',
    'Доброе утро': '🌅',
    'Добрый день': '☀️',
    'Добрый вечер': '🌇',
};

const greetingForTime = (date: Date): keyof typeof greetingIcons => {
    const hour = date.getHours();
    return hour < 5 ? 'Доброй ночи'
        : hour < 12 ? 'Доброе утро'
        : hour < 18 ? 'Добрый день' : 'Добрый вечер';
};

export const workspaceGreetingIcon = (date: Date): string => greetingIcons[greetingForTime(date)];

export const workspaceGreeting = (date: Date, user?: GreetingUser | null): string => {
    const greeting = greetingForTime(date);
    const name = [user?.firstName.trim(), user?.noPatronymic ? '' : user?.patronymic.trim()]
        .filter(Boolean).join(' ');
    return name ? `${greeting}, ${name}!` : `${greeting}!`;
};

const russianDate = new Intl.DateTimeFormat('ru-RU', {
    weekday: 'long', day: 'numeric', month: 'long', year: 'numeric',
});

export const workspaceDate = (date: Date): string => {
    const parts = russianDate.formatToParts(date);
    const value = (type: Intl.DateTimeFormatPartTypes) => parts.find((part) => part.type === type)?.value || '';
    const weekday = value('weekday');
    return `${weekday.charAt(0).toUpperCase()}${weekday.slice(1)}, ${value('day')} ${value('month')} ${value('year')}`;
};
