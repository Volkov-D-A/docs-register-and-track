import assert from 'node:assert/strict';
import test from 'node:test';
import { CoalescedRequest } from '../src/utils/coalescedRequest.js';

const controlledPromise = <T,>() => {
    let resolve!: (value: T) => void;
    let reject!: (error: Error) => void;
    const promise = new Promise<T>((done, fail) => { resolve = done; reject = fail; });
    return { promise, resolve, reject };
};

test('CoalescedRequest runs one trailing refresh for a burst', async () => {
    const request = new CoalescedRequest<number>();
    const first = controlledPromise<number>();
    const calls: number[] = [];
    const values: number[] = [];
    const handlers = { onSuccess: (value: number) => values.push(value) };
    const initial = request.refresh(() => { calls.push(1); return first.promise; }, handlers);
    const repeats = [2, 3, 4].map((value) => request.refresh(async () => {
        calls.push(value);
        return value;
    }, handlers));
    assert.deepEqual(calls, [1]);
    first.resolve(1);

    await Promise.all([initial, ...repeats]);
    assert.deepEqual(calls, [1, 4]);
    assert.deepEqual(values, [4]);
});

test('CoalescedRequest invalidation discards the queued repeat and stale failure callbacks', async () => {
    const request = new CoalescedRequest<number>();
    const pending = controlledPromise<number>();
    const calls: string[] = [];
    const handlers = {
        onSuccess: () => calls.push('success'),
        onError: () => calls.push('error'),
        onSettled: () => calls.push('settled'),
    };
    const initial = request.refresh(() => pending.promise, handlers);
    const trailing = request.refresh(async () => { calls.push('trailing'); return 2; }, handlers);
    request.invalidate();
    pending.reject(new Error('stale failure'));

    await Promise.all([initial, trailing]);
    assert.deepEqual(calls, []);
});
