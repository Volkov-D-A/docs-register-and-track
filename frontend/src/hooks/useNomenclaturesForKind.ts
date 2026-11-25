import { useEffect, useState } from 'react';
import { useOrganizationDay } from './useOrganizationDay';

export const useNomenclaturesForKind = (kindCode: string, errorLabel = 'Failed to load refs') => {
    const year = useOrganizationDay().slice(0, 4);
    const [nomenclatures, setNomenclatures] = useState<any[]>([]);

    useEffect(() => {
        let isMounted = true;
        setNomenclatures([]);

        const load = async () => {
            try {
                const { GetActiveForKind } = await import('../../wailsjs/go/services/NomenclatureService');
                const noms = await GetActiveForKind(kindCode);
                if (isMounted) {
                    setNomenclatures(noms || []);
                }
            } catch (error) {
                console.error(errorLabel, error);
            }
        };

        void load();

        return () => {
            isMounted = false;
        };
    }, [errorLabel, kindCode, year]);

    return nomenclatures;
};
