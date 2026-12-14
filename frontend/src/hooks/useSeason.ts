import { useEffect, useState } from 'react';

const seasons = ['winter', 'spring', 'summer', 'autumn'] as const;

function currentSeason() {
    return seasons[Math.floor(((new Date().getMonth() + 1) % 12) / 3)];
}

export function useSeason() {
    const [season, setSeason] = useState(currentSeason);

    useEffect(() => {
        let timer: number;
        function refresh() {
            window.clearTimeout(timer);
            const now = new Date();
            setSeason(currentSeason());
            const midnight = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
            timer = window.setTimeout(refresh, midnight.getTime() - now.getTime());
        }
        refresh();
        window.addEventListener('focus', refresh);
        return () => {
            window.clearTimeout(timer);
            window.removeEventListener('focus', refresh);
        };
    }, []);

    return season;
}
