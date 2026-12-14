import { render } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import BirthdayIllustration from '../../src/components/modals/BirthdayIllustration';

it('выбирает одну из трёх иллюстраций и сохраняет её до закрытия поздравления', () => {
    const random = vi.spyOn(Math, 'random');
    const variants = new Set<string>();
    for (const value of [0, 0.5, 0.999]) {
        random.mockReturnValue(value);
        const { container, rerender, unmount } = render(<BirthdayIllustration />);
        const illustration = container.innerHTML;
        variants.add(illustration);
        random.mockReturnValue(value === 0 ? 0.999 : 0);
        rerender(<BirthdayIllustration />);
        expect(container.innerHTML).toBe(illustration);
        unmount();
    }
    expect(variants.size).toBe(3);
});
