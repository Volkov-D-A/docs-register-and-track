import { AutoComplete, Select } from 'antd';
import { useEffect, useState } from 'react';
import { List } from '../../../wailsjs/go/services/DocumentPeopleService';

type Props = {
    organization?: string;
    directory: 'authors' | 'contacts';
    value?: string;
    onChange?: (value: string) => void;
    id?: string;
};

export function DocumentPersonInput({ organization = '', directory, ...input }: Props) {
    const [names, setNames] = useState<string[]>([]);
    const [loadError, setLoadError] = useState(false);
    useEffect(() => {
        let active = true;
        setNames([]);
        setLoadError(false);
        if (directory === 'authors' || organization) {
            void Promise.resolve().then(() => List(directory, organization)).then(items => {
                if (active) setNames(items.map(person => person.name));
            }).catch(() => { if (active) setLoadError(true); });
        }
        return () => { active = false; };
    }, [directory, organization]);
    const options = names.map(name => ({ label: name, value: name }));
    if (directory === 'authors') {
        return <Select {...input} allowClear notFoundContent={loadError ? 'Не удалось загрузить справочник' : undefined} showSearch={{ optionFilterProp: 'label' }} options={options} />;
    }
    return <AutoComplete {...input} options={options} disabled={!organization}
        filterOption={(query, option) => !!option?.value.toLowerCase().includes(query.toLowerCase())} />;
}
