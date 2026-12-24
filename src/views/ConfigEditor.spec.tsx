import React from 'react';
import { screen, render, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import ConfigEditor from './ConfigEditor';

describe('Config Editor', () => {
  it('should select basic license type as checked by default', async () => {
    const onOptionsChange = jest.fn();
    const options = { jsonData: {}, secureJsonFields: {} } as any;
    render(<ConfigEditor options={options} onOptionsChange={onOptionsChange} />);
    await waitFor(() => expect(screen.getByText('Connection')).toBeInTheDocument());
    onOptionsChange.mockClear(); // this is called on component render, so we need to clear it to avoid false positives
    expect(screen.getByLabelText('Free, Pro & Team')).toBeChecked();
    expect(screen.getByLabelText('Enterprise Server')).not.toBeChecked();
    expect(screen.queryByText('GitHub Enterprise Server URL')).not.toBeInTheDocument();
    expect(onOptionsChange).toHaveBeenCalledTimes(0);
    await userEvent.click(screen.getByLabelText('Enterprise Server'));
    expect(onOptionsChange).toHaveBeenCalledTimes(1);
    expect(screen.queryByText('GitHub Enterprise Server URL')).toBeInTheDocument();
  });
  it('should select enterprise license type as checked when the url is not empty', async () => {
    const onOptionsChange = jest.fn();
    const options = { jsonData: { githubUrl: 'https://foo.bar', enterpriseSubdomain: '' }, secureJsonFields: {} } as any;
    render(<ConfigEditor options={options} onOptionsChange={onOptionsChange} />);
    await waitFor(() => expect(screen.getByText('Connection')).toBeInTheDocument());
    onOptionsChange.mockClear();
    expect(screen.getByLabelText('Free, Pro & Team')).not.toBeChecked();
    expect(screen.getByLabelText('Enterprise Server')).toBeChecked();
    expect(screen.queryByText('GitHub Enterprise Server URL')).toBeInTheDocument();
    expect(onOptionsChange).toHaveBeenCalledTimes(0);
    await userEvent.click(screen.getByLabelText('Free, Pro & Team'));
    expect(onOptionsChange).toHaveBeenNthCalledWith(1, {
      jsonData: { githubUrl: '', enterpriseSubdomain: '', githubPlan: 'github-basic' },
      secureJsonFields: {},
    });
    expect(screen.queryByText('GitHub Enterprise URL')).not.toBeInTheDocument();
    await userEvent.click(screen.getByLabelText('Enterprise Cloud'));
    expect(onOptionsChange).toHaveBeenNthCalledWith(2, {
      jsonData: { githubUrl: '', enterpriseSubdomain: '', githubPlan: 'github-enterprise-cloud' },
      secureJsonFields: {},
    });
    await userEvent.click(screen.getByLabelText('Enterprise Server'));
    expect(screen.queryByText('GitHub Enterprise Server URL')).toBeInTheDocument();
    expect(onOptionsChange).toHaveBeenNthCalledWith(3, {
      jsonData: {githubUrl: 'https://foo.bar', enterpriseSubdomain: '', githubPlan: 'github-enterprise-server' },
      secureJsonFields: {},
    });
    await userEvent.click(screen.getByLabelText('Enterprise Cloud with Data Residency'));
    expect(onOptionsChange).toHaveBeenNthCalledWith(4, {
      jsonData: { githubUrl: '', enterpriseSubdomain: '', githubPlan: 'github-enterprise-cloud-data-residency' },
      secureJsonFields: {},
    });
    expect(screen.queryByText('GitHub Enterprise Cloud with Data Residency Subdomain')).toBeInTheDocument();
  });
  it('should select enterprise cloud with data residency as checked when the enterprise subdomain is not empty', async () => {
    const onOptionsChange = jest.fn();
    const options = { jsonData: { githubUrl: '', enterpriseSubdomain: 'foo' }, secureJsonFields: {} } as any;
    render(<ConfigEditor options={options} onOptionsChange={onOptionsChange} />);
    await waitFor(() => expect(screen.getByText('Connection')).toBeInTheDocument());
    onOptionsChange.mockClear();
    expect(screen.getByLabelText('Free, Pro & Team')).not.toBeChecked();
    expect(screen.getByLabelText('Enterprise Cloud with Data Residency')).toBeChecked();
    expect(screen.queryByText('GitHub Enterprise Cloud with Data Residency Subdomain')).toBeInTheDocument();
    expect(onOptionsChange).toHaveBeenCalledTimes(0);
    await userEvent.click(screen.getByLabelText('Free, Pro & Team'));
    expect(onOptionsChange).toHaveBeenNthCalledWith(1, {
      jsonData: { githubUrl: '', enterpriseSubdomain: '', githubPlan: 'github-basic' },
      secureJsonFields: {},
    });
    expect(screen.queryByText('GitHub Enterprise URL')).not.toBeInTheDocument();
    await userEvent.click(screen.getByLabelText('Enterprise Cloud'));
    expect(onOptionsChange).toHaveBeenNthCalledWith(2, {
      jsonData: { githubUrl: '', enterpriseSubdomain: '', githubPlan: 'github-enterprise-cloud' },
      secureJsonFields: {},
    });
    await userEvent.click(screen.getByLabelText('Enterprise Cloud with Data Residency'));
    expect(onOptionsChange).toHaveBeenNthCalledWith(3, {
      jsonData: { githubUrl: '', enterpriseSubdomain: 'foo', githubPlan: 'github-enterprise-cloud-data-residency' },
      secureJsonFields: {},
    });
    expect(screen.queryByText('GitHub Enterprise Cloud with Data Residency Subdomain')).toBeInTheDocument();
  });
});
